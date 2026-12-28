package content

// The photo of a dish: its versions and how each was allowed (D-99, D-116,
// D-143, D-144, D-183). A dish has at most one open version (waiting or
// changes_requested) and one approved version, and shows the open one, else the
// approved one. The item's row lock guards its versions (lock order: review
// requests, then items in ascending ID order). The callers have asked
// teamchange.Gate first.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// States of a photo version.
const (
	PhotoWaiting          = "waiting" // for the restaurant's onboarding approval
	PhotoChangesRequested = "changes_requested"
	PhotoApproved         = "approved"
	PhotoSuperseded       = "superseded"
)

// Sources of a photo (D-99). No API of a dashboard returns them (D-119).
const (
	SourceRestaurantOriginal = "restaurant_original"
	SourceAIGenerated        = "ai_generated"
)

// How a photo was confirmed (D-183).
const (
	ConfirmedInApp      = "in_app"
	ConfirmedOnboarding = "onboarding_approval"
	ConfirmedOnRequest  = "change_request"
)

// MaxPhotos is the most photos one save holds.
const MaxPhotos = 60

// The points of the integrity check (D-66, D-99, D-183).
var (
	originalChecklist = []string{"actual_dish", "no_added_or_removed_ingredients", "no_portion_change", "no_material_change"}
	aiChecklist       = []string{"matches_description", "no_absent_ingredients", "resembles_actual_dish"}
)

// PhotoTerms is what the person who saves says about the photos.
type PhotoTerms struct {
	Source    string          // empty for the restaurant
	Confirmed bool            // the restaurant's tick; for the team: the restaurant confirmed its rights
	Checklist map[string]bool // the team's
}

// PhotoChange is the new photo of one dish, or its removal.
type PhotoChange struct {
	Item     uuid.UUID
	Replaces *uuid.UUID // the shown version, nil: none
	Asset    *uuid.UUID // nil: remove the photo
	Original *uuid.UUID // the team: the photo as received, when Asset is edited
}

// Photo is the photo a dish shows.
type Photo struct {
	ID      uuid.UUID
	Item    uuid.UUID
	State   string // waiting, changes_requested or approved
	Comment *string
	SHA256  [32]byte
}

// currentPhoto is the open or approved version of a dish.
type currentPhoto struct {
	ID     uuid.UUID
	Source string
}

// dishPhotos are the versions of one dish that a save can replace.
type dishPhotos struct{ open, approved *currentPhoto }

// shown is the version the dish shows, nil without one.
func (d dishPhotos) shown() *currentPhoto {
	if d.open != nil {
		return d.open
	}
	return d.approved
}

// losesApproved says whether a change takes the approved version off the dish:
// a photo approved at once and every removal do, but during onboarding (state
// waiting) the team's removal takes only its own open version when there is one,
// and the dish shows the restaurant's approved photo again.
func (d dishPhotos) losesApproved(state string, removal bool) bool {
	return d.approved != nil && (state == PhotoApproved || (removal && d.open == nil))
}

// SetPhotos saves the photos of changes, all or none, as a, in the caller's
// transaction: p is what teamchange.Gate found and locked are the requests of
// the dishes (LockRequestsOfItems). An Owner's or Manager's photo is approved at
// once, the team's waits for the onboarding approval, and after onboarding it
// is approved on the restaurant's recorded request and told to the Owner. A
// replaced or removed version is superseded and its files are kept.
//
// The errors are 422 on photos (required, too_many), photos[i].item_id
// (duplicate, item_unknown), photos[i].asset_id (not_ready),
// photos[i].original_asset_id (not_ready, not_allowed, duplicate: the file of
// asset_id), source, confirmed and checklist; 409 photo_changed naming
// photos[i].replaces; and 409 photo_original_exists naming photos[i].item_id
// (an AI image is only for a dish without an original).
func SetPhotos(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a teamchange.Actor, locked []uuid.UUID,
	terms PhotoTerms, changes []PhotoChange, now time.Time,
) error {
	// The gate asks no request for a hide; a photo of the team needs one after
	// onboarding whatever pass it comes with (D-144).
	if a.Internal && p.Ended && p.Request == nil {
		return errors.New("content: a photo of the team after onboarding needs a recorded request")
	}
	source, checklist, err := checkPhotoTerms(p, a, terms, changes)
	if err != nil {
		return err
	}
	hashes, err := checkPhotoFiles(ctx, tx, rid, changes)
	if err != nil {
		return err
	}
	q := store.New(tx)
	items := make([]uuid.UUID, len(changes))
	for i, c := range changes {
		items[i] = c.Item
	}
	current, err := lockDishPhotos(ctx, q, rid, items)
	if err != nil {
		return err
	}
	if err := checkAgainstShown(source, changes, current); err != nil {
		return err
	}

	// An Owner's or Manager's photo, and the team's after onboarding, is
	// approved at once.
	state := PhotoApproved
	if a.Internal && !p.Ended {
		state = PhotoWaiting
	}
	if err := supersedePhotos(ctx, tx, rid, state, changes, current, locked, now); err != nil {
		return err
	}
	rows, err := q.LastPhotoNumbers(ctx, store.LastPhotoNumbersParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return fmt.Errorf("read photo numbers: %w", err)
	}
	last := make(map[uuid.UUID]int32, len(rows))
	for _, r := range rows {
		last[r.ItemID] = r.LastNo
	}

	w := photoWriter{tx: tx, q: q, pass: p, rid: rid, actor: a, source: source, checklist: checklist, state: state, now: now}
	for _, c := range changes {
		if c.Asset == nil {
			if err := w.remove(ctx, c.Item, current[c.Item]); err != nil {
				return err
			}
			continue
		}
		if err := w.add(ctx, c, last[c.Item]+1, hashes[*c.Asset]); err != nil {
			return err
		}
	}
	return nil
}

// checkPhotoTerms checks what the save says, before anything is read. It returns
// the source of the new photos and the checklist to store with them; a save
// that only removes photos needs neither.
func checkPhotoTerms(p teamchange.Pass, a teamchange.Actor, terms PhotoTerms, changes []PhotoChange) (string, map[string]bool, error) {
	switch {
	case len(changes) == 0:
		return "", nil, fieldError("photos", "required")
	case len(changes) > MaxPhotos:
		return "", nil, fieldError("photos", "too_many")
	}
	errs := map[string]string{}
	seen := map[uuid.UUID]bool{}
	adding := false
	for i, c := range changes {
		if seen[c.Item] {
			errs[fmt.Sprintf("photos[%d].item_id", i)] = "duplicate"
		}
		seen[c.Item] = true
		// Only the team edits a photo, and keeps it as it was received too.
		if c.Original != nil {
			switch {
			case !a.Internal || c.Asset == nil:
				errs[fmt.Sprintf("photos[%d].original_asset_id", i)] = "not_allowed"
			case *c.Original == *c.Asset: // one file is not an edit of itself
				errs[fmt.Sprintf("photos[%d].original_asset_id", i)] = "duplicate"
			}
		}
		adding = adding || c.Asset != nil
	}
	var source string
	var points []string
	if !a.Internal {
		if terms.Source != "" {
			errs["source"] = "not_allowed"
		}
		if len(terms.Checklist) > 0 {
			errs["checklist"] = "not_allowed"
		}
		if adding && !terms.Confirmed {
			errs["confirmed"] = "required"
		}
		// The one tick of the restaurant says every point of an original (D-183).
		source, points = SourceRestaurantOriginal, originalChecklist
	} else if adding {
		switch terms.Source {
		case SourceRestaurantOriginal:
			source, points = terms.Source, originalChecklist
			if p.Ended && !terms.Confirmed {
				errs["confirmed"] = "required"
			}
		case SourceAIGenerated:
			source, points = terms.Source, aiChecklist
		case "":
			errs["source"] = "required"
		default:
			errs["source"] = "invalid"
		}
		for _, point := range points {
			if !terms.Checklist[point] {
				errs["checklist"] = "incomplete"
			}
		}
	}
	if len(errs) != 0 {
		return "", nil, apperr.Invalid("validation", errs)
	}
	checklist := make(map[string]bool, len(points))
	for _, point := range points {
		checklist[point] = true
	}
	return source, checklist, nil
}

// checkPhotoFiles refuses a file that is not a checked dish photo of the
// restaurant, and returns the SHA-256 of each.
func checkPhotoFiles(ctx context.Context, tx pgx.Tx, rid uuid.UUID, changes []PhotoChange) (map[uuid.UUID][32]byte, error) {
	var files []uuid.UUID
	for _, c := range changes {
		for _, id := range []*uuid.UUID{c.Asset, c.Original} {
			if id != nil {
				files = append(files, *id)
			}
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	hashes, err := media.CheckedAssets(ctx, tx, rid, files, media.PurposeDishPhoto)
	if err != nil {
		return nil, err
	}
	errs := map[string]string{}
	for i, c := range changes {
		for field, id := range map[string]*uuid.UUID{"asset_id": c.Asset, "original_asset_id": c.Original} {
			if id == nil {
				continue
			}
			if _, ok := hashes[*id]; !ok {
				errs[fmt.Sprintf("photos[%d].%s", i, field)] = "not_ready"
			}
		}
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid("validation", errs)
	}
	return hashes, nil
}

// lockDishPhotos locks the dishes in ascending ID order and reads their open
// and approved versions; items are those of the changes, in their order.
func lockDishPhotos(ctx context.Context, q *store.Queries, rid uuid.UUID, items []uuid.UUID) (map[uuid.UUID]dishPhotos, error) {
	got, err := q.LockPhotoItems(ctx, store.LockPhotoItemsParams{RestaurantID: rid, Ids: items})
	if err != nil {
		return nil, fmt.Errorf("lock items: %w", err)
	}
	out := make(map[uuid.UUID]dishPhotos, len(got))
	for _, id := range got {
		out[id] = dishPhotos{}
	}
	errs := map[string]string{}
	for i, id := range items {
		if _, ok := out[id]; !ok { // archived, unknown or another restaurant's
			errs[fmt.Sprintf("photos[%d].item_id", i)] = "item_unknown"
		}
	}
	if len(errs) != 0 {
		return nil, apperr.Invalid("validation", errs)
	}
	rows, err := q.CurrentPhotosOfItems(ctx, store.CurrentPhotosOfItemsParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return nil, fmt.Errorf("read photos: %w", err)
	}
	for _, r := range rows {
		d := out[r.ItemID]
		if v := (&currentPhoto{ID: r.ID, Source: r.Source}); r.State == PhotoApproved {
			d.approved = v
		} else {
			d.open = v
		}
		out[r.ItemID] = d
	}
	return out, nil
}

// checkAgainstShown compares each change with what its dish shows now: the
// version it replaces, and no AI image over an original photo (D-99).
func checkAgainstShown(source string, changes []PhotoChange, current map[uuid.UUID]dishPhotos) error {
	stale, original := map[string]string{}, map[string]string{}
	for i, c := range changes {
		shown := current[c.Item].shown()
		var id uuid.UUID
		if shown != nil {
			id = shown.ID
		}
		if (c.Replaces == nil) != (shown == nil) || (c.Replaces != nil && *c.Replaces != id) {
			stale[fmt.Sprintf("photos[%d].replaces", i)] = "changed"
		}
		if source == SourceAIGenerated && c.Asset != nil && shown != nil && shown.Source == SourceRestaurantOriginal {
			original[fmt.Sprintf("photos[%d].item_id", i)] = "photo_original_exists"
		}
	}
	if len(stale) != 0 {
		return &apperr.Error{Kind: apperr.Conflict, Code: "photo_changed", Fields: stale,
			Message: "A photo was changed since you opened it. Reload and try again."}
	}
	if len(original) != 0 {
		return &apperr.Error{Kind: apperr.Conflict, Code: "photo_original_exists", Fields: original,
			Message: "This dish has an original photo, so it takes no AI image."}
	}
	return nil
}

// supersedePhotos supersedes what the changes replace, before the new versions
// are written (one open and one approved version per dish): always the open
// version, and the approved one by losesApproved. A replaced waiting version
// leaves the sent approval that holds it.
func supersedePhotos(ctx context.Context, tx pgx.Tx, rid uuid.UUID, state string, changes []PhotoChange,
	current map[uuid.UUID]dishPhotos, locked []uuid.UUID, now time.Time,
) error {
	var all, open []uuid.UUID
	for _, c := range changes {
		d := current[c.Item]
		if d.open != nil {
			all, open = append(all, d.open.ID), append(open, d.open.ID)
		}
		if d.losesApproved(state, c.Asset == nil) {
			all = append(all, d.approved.ID)
		}
	}
	if len(all) == 0 {
		return nil
	}
	q := store.New(tx)
	if err := q.SupersedePhotos(ctx, store.SupersedePhotosParams{RestaurantID: rid, Ids: all}); err != nil {
		return fmt.Errorf("supersede photos: %w", err)
	}
	if len(open) == 0 {
		return nil
	}
	set, err := q.SetAsidePhotoTargets(ctx, store.SetAsidePhotoTargetsParams{RestaurantID: rid, Ids: open, Now: ts(now)})
	if err != nil {
		return fmt.Errorf("set aside photo targets: %w", err)
	}
	return countSetAside(ctx, tx, rid, set, locked, now)
}

// photoWriter writes the changes of one save, after the old versions were
// superseded.
type photoWriter struct {
	tx        pgx.Tx
	q         *store.Queries
	pass      teamchange.Pass
	rid       uuid.UUID
	actor     teamchange.Actor
	source    string
	checklist map[string]bool
	state     string // of every new version
	now       time.Time
	review    *photoReview // nil: a save's approval, not the onboarding one
}

// photoReview is the target of the onboarding approval that an approval decides.
type photoReview struct{ request, target uuid.UUID }

// remove records that the dish lost the photo it showed.
func (w photoWriter) remove(ctx context.Context, item uuid.UUID, had dishPhotos) error {
	shown := had.shown()
	if shown == nil {
		return nil
	}
	if had.losesApproved(w.state, true) {
		if err := w.point(ctx, item, uuid.NullUUID{}); err != nil {
			return err
		}
	}
	event, err := recordPhotoRemoved(ctx, w.tx, w.rid, shown.ID, item)
	if err != nil {
		return err
	}
	return w.tell(ctx, item, event)
}

// recordPhotoRemoved records that a dish lost the version it showed.
func recordPhotoRemoved(ctx context.Context, tx pgx.Tx, rid, version, item uuid.UUID) (uuid.UUID, error) {
	return audit.Record(ctx, tx, audit.Event{Name: "photo_version.removed", RestaurantID: rid, TargetType: "photo_version",
		TargetID: version, Payload: map[string]any{"item_id": item.String()}})
}

// add writes the new version of a dish's photo, number no; sum is the hash of
// the shown file.
func (w photoWriter) add(ctx context.Context, c PhotoChange, no int32, sum [32]byte) error {
	id := ids.New()
	p := store.InsertPhotoVersionParams{ID: id, RestaurantID: w.rid, ItemID: c.Item, VersionNo: no, Source: w.source,
		SourceAssetID: *c.Asset, ContentSha256: sum[:], State: w.state, CreatedBy: w.actor.UserID, Now: ts(w.now)}
	if c.Original != nil { // the team edited it: both files are kept (D-66)
		p.SourceAssetID, p.EditedAssetID = *c.Original, uuid.NullUUID{UUID: *c.Asset, Valid: true}
	}
	var err error
	if p.IntegrityChecklist, err = json.Marshal(w.checklist); err != nil {
		return fmt.Errorf("encode checklist: %w", err)
	}
	if w.state == PhotoApproved {
		via := ConfirmedInApp
		if w.actor.Internal {
			via = ConfirmedOnRequest
		}
		p.ConfirmedBy, p.ConfirmedAt = uuid.NullUUID{UUID: w.actor.UserID, Valid: true}, ts(w.now)
		p.ConfirmedVia = pgtype.Text{String: via, Valid: true}
	}
	if err := w.q.InsertPhotoVersion(ctx, p); err != nil {
		return fmt.Errorf("insert photo version: %w", err)
	}
	var edited any
	if p.EditedAssetID.Valid {
		edited = p.EditedAssetID.UUID.String()
	}
	if _, err := audit.Record(ctx, w.tx, audit.Event{Name: "photo_version.created", RestaurantID: w.rid, TargetType: "photo_version",
		TargetID: id, Payload: map[string]any{"version_no": no, "source": w.source, "source_asset_id": p.SourceAssetID.String(),
			"edited_asset_id": edited}}); err != nil {
		return err
	}
	if _, err := audit.Record(ctx, w.tx, audit.Event{Name: "photo_version.integrity_checklist_completed", RestaurantID: w.rid,
		TargetType: "photo_version", TargetID: id, Payload: map[string]any{"checklist": w.checklist}}); err != nil {
		return err
	}
	if w.state != PhotoApproved {
		return nil // nothing to tell: the team's photo waits only during onboarding
	}
	event, err := w.approve(ctx, c.Item, id, sum)
	if err != nil {
		return err
	}
	return w.tell(ctx, c.Item, event)
}

// approve records the approval of a version, at once by a save or with its
// target by the onboarding approval, and points the dish at it. It returns the
// approval.recorded event.
func (w photoWriter) approve(ctx context.Context, item, version uuid.UUID, sum [32]byte) (uuid.UUID, error) {
	capacity, channel := CapacityRestaurantApprover, ChannelSaveAndApprove
	var request, target *uuid.UUID
	if w.actor.Internal {
		capacity, request = CapacityOnRequest, w.pass.Request
	}
	if w.review != nil {
		channel, target = ChannelReview, &w.review.target
	}
	if err := w.point(ctx, item, uuid.NullUUID{UUID: version, Valid: true}); err != nil {
		return uuid.Nil, err
	}
	id := ids.New()
	if err := w.q.InsertPhotoApproval(ctx, store.InsertPhotoApprovalParams{ID: id, RestaurantID: w.rid, TargetID: version,
		TargetContentSha256: sum[:], ApproverUserID: w.actor.UserID, ApproverCapacity: capacity, Channel: channel,
		Now: ts(w.now), ReviewTargetID: nullID(target), ChangeRequestID: nullID(request)}); err != nil {
		return uuid.Nil, fmt.Errorf("insert approval: %w", err)
	}
	var sent *sentRequest
	if w.review != nil {
		var err error
		if sent, err = decideOneTarget(ctx, w.tx, store.DecideTargetParams{RestaurantID: w.rid, ReviewRequestID: w.review.request,
			ID: w.review.target, Decision: DecisionApproved, ApprovalID: uuid.NullUUID{UUID: id, Valid: true}, Now: ts(w.now),
			DecidedBy: uuid.NullUUID{UUID: w.actor.UserID, Valid: true}}, w.now); err != nil {
			return uuid.Nil, err
		}
	}
	return recordApproval(ctx, w.tx, w.rid, approvalRecord{subject: "photo_version", targetType: "photo_version", id: id, target: version,
		sha256: sum, approver: w.actor.UserID, capacity: capacity, channel: channel, approvedAt: w.now, changeRequest: request,
		sent: sent}, w.now)
}

// decideOneTarget decides a pending photo or branding target of the onboarding
// approval and keeps the request's counts.
func decideOneTarget(ctx context.Context, tx pgx.Tx, p store.DecideTargetParams, now time.Time) (*sentRequest, error) {
	n, err := store.New(tx).DecideTarget(ctx, p)
	if err != nil {
		return nil, fmt.Errorf("decide review target: %w", err)
	}
	if n != 1 {
		return nil, errTargetDecided
	}
	return countDecision(ctx, tx, p.RestaurantID, p.ReviewRequestID, p.Decision, now)
}

// approveWaitingPhotos approves the waiting photos of dishes, the targets of the
// onboarding approval request, as by, who ticked that the photos may be used.
// The approved version of each dish is superseded first (one approved version
// per dish), then the waiting one is approved and the dish points at it. The
// caller locked the items.
func approveWaitingPhotos(ctx context.Context, tx pgx.Tx, rid, request, by uuid.UUID, dishes []MenuDish, now time.Time) error {
	if len(dishes) == 0 {
		return nil
	}
	q := store.New(tx)
	items := make([]uuid.UUID, len(dishes))
	for i, d := range dishes {
		items[i] = d.ID
	}
	current, err := q.CurrentPhotosOfItems(ctx, store.CurrentPhotosOfItemsParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return fmt.Errorf("read photos: %w", err)
	}
	var approved []uuid.UUID
	for _, v := range current {
		if v.State == PhotoApproved {
			approved = append(approved, v.ID)
		}
	}
	if err := q.SupersedePhotos(ctx, store.SupersedePhotosParams{RestaurantID: rid, Ids: approved}); err != nil {
		return fmt.Errorf("supersede photos: %w", err)
	}
	w := photoWriter{tx: tx, q: q, rid: rid, actor: teamchange.Actor{UserID: by}, now: now}
	for _, d := range dishes {
		n, err := q.ApproveWaitingPhoto(ctx, store.ApproveWaitingPhotoParams{RestaurantID: rid, ID: d.Photo.ID,
			ConfirmedBy: uuid.NullUUID{UUID: by, Valid: true}, Now: ts(now), ConfirmedVia: pgtype.Text{String: ConfirmedOnboarding, Valid: true}})
		if err != nil {
			return fmt.Errorf("approve photo: %w", err)
		}
		if n != 1 {
			return errContentChanged
		}
		w.review = &photoReview{request: request, target: *d.Photo.TargetID}
		if _, err := w.approve(ctx, d.ID, d.Photo.ID, d.Photo.SHA256); err != nil {
			return err
		}
	}
	return nil
}

// removeLeftPhotos takes off the photos that the onboarding approval did not
// hold: those of dishes the menu does not show, as they have no text. Only that
// approval approves a waiting photo, so after it they would wait for good. The
// caller holds the restaurant row, which every save of a photo locks first.
func removeLeftPhotos(ctx context.Context, tx pgx.Tx, rid uuid.UUID) error {
	left, err := store.New(tx).SupersedeOpenPhotos(ctx, rid)
	if err != nil {
		return fmt.Errorf("supersede photos left out: %w", err)
	}
	for _, v := range left {
		if _, err := recordPhotoRemoved(ctx, tx, rid, v.ID, v.ItemID); err != nil {
			return err
		}
	}
	return nil
}

// sendBackPhoto sends the waiting photo of target back with the comment of by,
// and returns who uploaded it. The caller locked the items.
func sendBackPhoto(ctx context.Context, tx pgx.Tx, rid, request, by uuid.UUID, target store.RequestTargetsRow, comment string,
	now time.Time,
) (uuid.UUID, error) {
	q := store.New(tx)
	uploader, err := q.SendBackPhoto(ctx, store.SendBackPhotoParams{RestaurantID: rid, ID: target.TargetID,
		Comment: pgtype.Text{String: comment, Valid: true}})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, errContentChanged
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("send photo back: %w", err)
	}
	sent, err := decideOneTarget(ctx, tx, store.DecideTargetParams{RestaurantID: rid, ReviewRequestID: request, ID: target.ID,
		Decision: DecisionChangesRequested, Comment: pgtype.Text{String: comment, Valid: true}, Now: ts(now),
		DecidedBy: uuid.NullUUID{UUID: by, Valid: true}}, now)
	if err != nil {
		return uuid.Nil, err
	}
	requestID, seconds := sent.payload(now)
	_, err = audit.Record(ctx, tx, audit.Event{Name: "review.changes_requested", RestaurantID: rid, TargetType: "photo_version",
		TargetID: target.TargetID, Payload: map[string]any{"review_request_id": requestID, "target_type": "photo_version",
			"target_id": target.TargetID.String(), "seconds_since_sent": seconds, "on_behalf": false, "evidence_method": nil,
			"agreed_by_user_id": nil}})
	return uploader, err
}

func (w photoWriter) point(ctx context.Context, item uuid.UUID, version uuid.NullUUID) error {
	if err := w.q.PointItemAtPhoto(ctx, store.PointItemAtPhotoParams{RestaurantID: w.rid, ID: item, VersionID: version, Now: ts(w.now)}); err != nil {
		return fmt.Errorf("point item at photo: %w", err)
	}
	return nil
}

// tell records the change of a dish's photo for the Owner (D-144).
func (w photoWriter) tell(ctx context.Context, item, event uuid.UUID) error {
	return w.pass.Tell(ctx, w.tx, w.rid, w.actor,
		teamchange.Change{Kind: teamchange.KindPhoto, SubjectType: "item", SubjectID: item, EventID: event}, w.now)
}

// ShownPhotos returns, by item, the photo each unarchived dish of the
// restaurant shows.
func ShownPhotos(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (map[uuid.UUID]Photo, error) {
	rows, err := store.New(tx).ShownPhotos(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("read photos: %w", err)
	}
	out := make(map[uuid.UUID]Photo, len(rows))
	for _, r := range rows {
		out[r.ItemID] = photoOf(r)
	}
	return out, nil
}

// ShownPhoto is ShownPhotos for one dish that is not archived, nil without a
// photo.
func ShownPhoto(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID) (*Photo, error) {
	row, err := store.New(tx).ShownPhotoOfItem(ctx, store.ShownPhotoOfItemParams{RestaurantID: rid, ItemID: item})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // the dish has no photo
	}
	if err != nil {
		return nil, fmt.Errorf("read photo: %w", err)
	}
	p := photoOf(store.ShownPhotosRow(row))
	return &p, nil
}

func photoOf(r store.ShownPhotosRow) Photo {
	p := Photo{ID: r.ID, Item: r.ItemID, State: r.State, SHA256: toArray(r.ContentSha256)}
	if r.ReviewComment.Valid {
		p.Comment = &r.ReviewComment.String
	}
	return p
}
