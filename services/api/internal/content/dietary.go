package content

// The restaurant's confirmation of a version's diet and allergen details
// (D-117; doc 04 §7 invariant 7). PublicDietary is the only function that reads
// the details for a public reader.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
)

// How a confirmation was given.
const (
	ViaApp      = "app"
	ViaPhone    = "phone"
	ViaWhatsApp = "whatsapp"
)

// What a version's diet details are.
const (
	DietaryNone      = "none" // it has none
	DietaryNeeded    = "needed"
	DietaryConfirmed = "confirmed"
)

// MaxConfirmations is how many versions one confirmation covers.
const MaxConfirmations = 300

// Confirmation says who confirmed a version's diet and allergen details.
type Confirmation struct {
	By         uuid.UUID // an Owner or Manager
	At         time.Time
	Via        string
	RecordedBy *uuid.UUID // the team member, unless given in the app
}

// Seen names a version and the hash of the content its confirmer saw.
type Seen struct {
	Revision uuid.UUID
	SHA256   [32]byte
}

func hasDietary(c ItemContent) bool {
	return c.DietaryClass != "" || c.JainFriendly || c.Vegan || allergenState(c.AllergenState) != AllergenNotProvided
}

// DietaryState is DietaryNone, DietaryNeeded or DietaryConfirmed.
func DietaryState(c ItemContent, conf *Confirmation) string {
	switch {
	case !hasDietary(c):
		return DietaryNone
	case conf == nil:
		return DietaryNeeded
	}
	return DietaryConfirmed
}

// PublicDietary is c as a public reader may see it: details nobody confirmed
// read as not provided, "contains no allergens" included.
func PublicDietary(c ItemContent, conf *Confirmation) ItemContent {
	if conf == nil {
		c.DietaryClass, c.JainFriendly, c.Vegan = "", false, false
		c.AllergenState, c.AllergenCodes = AllergenNotProvided, []string{}
	}
	return c
}

// Carry is the confirmation of the next version: the prior one's, only when
// nothing but the offer changed (invariant 7).
func Carry(prior *ItemContent, conf *Confirmation, next ItemContent) *Confirmation {
	if prior == nil || conf == nil {
		return nil
	}
	for _, field := range ChangedFields(*prior, next) {
		if !slices.Contains([]string{"offers", "offer_valid_from", "offer_valid_to"}, field) {
			return nil
		}
	}
	return conf
}

// ConfirmedBySave says whether an Owner's or Manager's Save of next confirms
// its details: with the tick, or when every detail it has was changed in this
// Save or already confirmed on the version they edited. prior is that version,
// nil for a new item.
func ConfirmedBySave(prior *ItemContent, conf *Confirmation, next ItemContent, ticked bool) bool {
	if ticked || conf != nil {
		return true
	}
	was := ItemContent{AllergenState: AllergenNotProvided}
	if prior != nil {
		was = *prior
	}
	switch {
	case next.DietaryClass != "" && next.DietaryClass == was.DietaryClass:
		return false
	case next.JainFriendly && was.JainFriendly, next.Vegan && was.Vegan:
		return false
	case allergenState(next.AllergenState) == AllergenNotProvided:
		return true
	}
	return allergenState(next.AllergenState) != allergenState(was.AllergenState) ||
		!slices.Equal(slices.Sorted(slices.Values(next.AllergenCodes)), slices.Sorted(slices.Values(was.AllergenCodes)))
}

// SetConfirmation stores conf on the revision; nil clears it. A new
// confirmation (record true) is written to the audit record, never the details.
// The caller holds the item lock.
func SetConfirmation(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID, conf *Confirmation, record bool) error {
	p := store.SetDietaryConfirmationParams{RestaurantID: rid, ID: revision}
	if conf != nil {
		p.ConfirmedBy = uuid.NullUUID{UUID: conf.By, Valid: true}
		p.ConfirmedAt = pgtype.Timestamptz{Time: conf.At, Valid: true}
		p.ConfirmedVia = pgText(conf.Via)
		p.RecordedBy = nullID(conf.RecordedBy)
	}
	if err := store.New(tx).SetDietaryConfirmation(ctx, p); err != nil {
		return fmt.Errorf("store dietary confirmation: %w", err)
	}
	if conf == nil || !record {
		return nil
	}
	_, err := recordConfirmation(ctx, tx, rid, revision, *conf)
	return err
}

func recordConfirmation(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID, conf Confirmation) (uuid.UUID, error) {
	var recorder any
	if conf.RecordedBy != nil {
		recorder = conf.RecordedBy.String()
	}
	return audit.Record(ctx, tx, audit.Event{Name: "item.dietary_confirmed", RestaurantID: rid, TargetType: "revision", TargetID: revision,
		Payload: map[string]any{"revision_id": revision.String(), "via": conf.Via, "confirmed_by": conf.By.String(), "recorded_by": recorder}})
}

// confirmationOf is the confirmation a stored revision has, nil without one.
func confirmationOf(by uuid.NullUUID, at pgtype.Timestamptz, via pgtype.Text, recordedBy uuid.NullUUID) *Confirmation {
	if !by.Valid {
		return nil
	}
	c := &Confirmation{By: by.UUID, At: at.Time.UTC(), Via: via.String}
	if recordedBy.Valid {
		id := recordedBy.UUID
		c.RecordedBy = &id
	}
	return c
}

// confirmApproved confirms, for by in the app, the details of a version that
// by just approved, when it has any.
func confirmApproved(ctx context.Context, tx pgx.Tx, rid, revision, by uuid.UUID, now time.Time) error {
	r, err := loadRevision(ctx, store.New(tx), rid, revision)
	if err != nil {
		return err
	}
	if !hasDietary(r.Content) {
		return nil
	}
	return SetConfirmation(ctx, tx, rid, revision, &Confirmation{By: by, At: now, Via: ViaApp}, true)
}

// Confirmed is one version that was just confirmed.
type Confirmed struct {
	Item, Event uuid.UUID
}

// ConfirmDietary confirms the details of the approved or open versions seen,
// all or none. conf.At must be no earlier than each version, nor than the moment
// it was sent for approval, and no later than now. One that the team records
// never replaces a confirmation that stands. It locks the items, then the revisions (lock order).
func ConfirmDietary(ctx context.Context, tx pgx.Tx, rid uuid.UUID, seen []Seen, conf Confirmation, now time.Time) ([]Confirmed, error) {
	switch {
	case len(seen) == 0:
		return nil, fieldError("versions", "versions_required")
	case len(seen) > MaxConfirmations:
		return nil, fieldError("versions", "too_many_versions")
	case conf.At.After(now.Add(time.Minute)): // a browser clock that runs a little ahead
		return nil, fieldError("confirmed_at", "confirmed_at_invalid")
	}
	q := store.New(tx)
	ids := make([]uuid.UUID, 0, len(seen))
	for _, s := range seen {
		ids = append(ids, s.Revision)
	}
	items, err := q.ItemsOfRevisions(ctx, store.ItemsOfRevisionsParams{RestaurantID: rid, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("find items: %w", err)
	}
	for _, item := range items {
		if _, err := q.LockItem(ctx, store.LockItemParams{RestaurantID: rid, ID: item}); errors.Is(err, pgx.ErrNoRows) {
			return nil, errRevisionNotFound
		} else if err != nil {
			return nil, fmt.Errorf("lock item: %w", err)
		}
	}
	out := make([]Confirmed, 0, len(seen))
	for _, s := range seen {
		row, err := q.RevisionForUpdate(ctx, store.RevisionForUpdateParams{RestaurantID: rid, ID: s.Revision})
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errRevisionNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("load revision: %w", err)
		}
		if !slices.Contains(items, row.ItemID) {
			return nil, errRevisionNotFound // its item is archived
		}
		if row.State == StateSuperseded || row.State == StateDiscarded || toArray(row.ContentSha256) != s.SHA256 {
			return nil, errContentChanged
		}
		if conf.RecordedBy != nil && row.DietaryConfirmedBy.Valid {
			return nil, errContentChanged
		}
		since := row.CreatedAt.Time
		if row.SubmittedAt.Valid && row.SubmittedAt.Time.After(since) {
			since = row.SubmittedAt.Time // a draft's content can change until it is sent
		}
		if conf.At.Before(since.Truncate(time.Minute)) { // a time entered by the minute
			return nil, fieldError("confirmed_at", "confirmed_at_invalid")
		}
		if err := SetConfirmation(ctx, tx, rid, s.Revision, &conf, false); err != nil {
			return nil, err
		}
		event, err := recordConfirmation(ctx, tx, rid, s.Revision, conf)
		if err != nil {
			return nil, err
		}
		out = append(out, Confirmed{Item: row.ItemID, Event: event})
	}
	return out, nil
}

// ApprovedRevision reads one approved revision, the version a Save edits when
// the item has no open one.
func ApprovedRevision(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID) (Approved, error) {
	r, err := store.New(tx).RevisionForUpdate(ctx, store.RevisionForUpdateParams{RestaurantID: rid, ID: revision})
	if err != nil {
		return Approved{}, fmt.Errorf("load approved revision: %w", err)
	}
	return Approved{ID: r.ID, RevisionNo: r.RevisionNo, SHA256: toArray(r.ContentSha256),
		Confirmation: confirmationOf(r.DietaryConfirmedBy, r.DietaryConfirmedAt, r.DietaryConfirmedVia, r.DietaryRecordedBy),
		Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan,
			r.AllergenState, r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
			r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}, nil
}

// HeldBy returns the sent review requests that hold the revision as a pending
// target, without locking them.
func HeldBy(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID) ([]uuid.UUID, error) {
	got, err := store.New(tx).OpenRequestsOf(ctx, store.OpenRequestsOfParams{RestaurantID: rid, RevisionID: revision})
	if err != nil {
		return nil, fmt.Errorf("read review requests: %w", err)
	}
	return got, nil
}

// SetAsideReplaced sets aside the pending targets of sent requests on a waiting
// revision that a Save replaces (decision replaced). locked are the requests
// the caller locked before the item.
func SetAsideReplaced(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID, locked []uuid.UUID, now time.Time) error {
	set, err := store.New(tx).SetAsideRevisionTargets(ctx, store.SetAsideRevisionTargetsParams{RestaurantID: rid, RevisionID: revision, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("set aside replaced targets: %w", err)
	}
	return countSetAside(ctx, tx, rid, set, locked, now)
}

// Waiting is an approved version whose details nobody confirmed.
type Waiting struct {
	Item, Revision uuid.UUID
	Content        ItemContent // the name and the diet fields only
	SHA256         [32]byte
}

// WaitingDietary lists the unconfirmed approved versions of the menu.
func WaitingDietary(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]Waiting, error) {
	rows, err := store.New(tx).UnconfirmedDietary(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("list unconfirmed details: %w", err)
	}
	out := make([]Waiting, 0, len(rows))
	for _, r := range rows {
		out = append(out, Waiting{Item: r.ItemID, Revision: r.ID, SHA256: toArray(r.ContentSha256), Content: ItemContent{NameEN: r.NameEn,
			DietaryClass: r.DietaryClass.String, JainFriendly: r.JainFriendly, Vegan: r.Vegan, AllergenState: r.AllergenState,
			AllergenCodes: nonNil(r.AllergenCodes)}})
	}
	return out, nil
}
