package branding

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/branding/store"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/media"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// The states of a version.
const (
	StateWaiting          = "waiting" // for the restaurant's approval
	StateChangesRequested = "changes_requested"
	StateApproved         = "approved"
	StateSuperseded       = "superseded"
)

// The capacities of an approval of branding (D-12, D-144).
const (
	capacityApprover  = "restaurant_approver"
	capacityOnRequest = "menuly_on_request"
)

const targetType = "branding_revision"

// The channels of an approval of branding.
const (
	channelSave   = "in_app_save_and_approve"
	channelReview = "in_app_review"
)

// pictureTTL is how long the link to a picture works (D-184).
const pictureTTL = 15 * time.Minute

var (
	errChanged = apperr.New(apperr.Conflict, "branding_changed",
		"The branding changed since this page was read. Read it again.")
	errPictureCapability = apperr.New(apperr.Forbidden, "forbidden_capability", "You may not approve pictures.")
	errNoPicture         = apperr.New(apperr.NotFound, "not_found", "No such picture.")
)

// Revision is one version of a restaurant's branding.
type Revision struct {
	ID      uuid.UUID
	No      int32
	State   string
	Comment *string // what the restaurant asked to change
	Content
	SHA256 [32]byte
}

// Template is a menu design.
type Template struct{ Key, Name string }

// Page is what the branding page reads.
type Page struct {
	Templates   []Template
	DisplayName string // as it is live
	Onboarding  string // teamchange.OnboardingOpen, OnboardingWaiting or OnboardingEnded
	Shown       *Revision
	// Ticked are the logo and cover that the reader's Save needs no tick for.
	Ticked []uuid.UUID
}

// SaveInput is one Save of the whole branding.
type SaveInput struct {
	Content
	// Replaces is the version that was shown when the page was read; nil: none.
	Replaces *uuid.UUID
	// Confirmed: a new logo or cover may be used by the restaurant.
	Confirmed bool
	// MayApprovePictures: a restaurant's member may put a new logo or cover live,
	// as approving a photo asks.
	MayApprovePictures bool
}

// Service is a restaurant's branding. Every method runs in one transaction
// scoped to the restaurant; the routes have checked who may call it.
type Service struct {
	Pool     *pgxpool.Pool       // app_tenant
	Storage  media.Storage       // nil: object storage is not configured
	Now      func() time.Time    // nil: time.Now
	Notifier teamchange.Notifier // the Owner's email of the team's changes; nil: none
	// AfterSave keeps the translations of the restaurant's words and its open
	// approvals right, in the transaction of a Save that stored a version:
	// saved is it and ended are the versions it replaced.
	AfterSave func(ctx context.Context, tx pgx.Tx, rid uuid.UUID, saved Revision, ended []uuid.UUID, now time.Time) error
	Live      livemenu.Hook // takes the approved branding into the live menu; required
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Shown returns the open version of rid, else its approved one, else nil.
func Shown(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (*Revision, error) {
	row, err := store.New(tx).ShownRevision(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the branding: %w", err)
	}
	return revisionOf(row), nil
}

// Approved returns the approved version of rid, else nil.
func Approved(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (*Revision, error) {
	row, err := store.New(tx).ApprovedRevision(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the approved branding: %w", err)
	}
	return revisionOf(store.ShownRevisionRow(row)), nil
}

// ByID returns the version id of rid's branding, whatever its state: the one a
// version of the live menu holds.
func ByID(ctx context.Context, tx pgx.Tx, rid, id uuid.UUID) (*Revision, error) {
	row, err := store.New(tx).RevisionByID(ctx, store.RevisionByIDParams{RestaurantID: rid, ID: id})
	if err != nil {
		return nil, fmt.Errorf("read the branding version: %w", err)
	}
	return revisionOf(store.ShownRevisionRow(row)), nil
}

func revisionOf(row store.ShownRevisionRow) *Revision {
	r := &Revision{ID: row.ID, No: row.RevisionNo, State: row.State, SHA256: [32]byte(row.ContentSha256), Content: Content{
		DisplayName: row.DisplayName, Slogan: row.SloganEn.String, Description: row.DescriptionEn.String,
		Template: row.TemplateKey, MainColour: row.MainColour.String, AccentColour: row.AccentColour.String,
		Effects: row.Effects, GoogleRating: row.GoogleRating, GoogleReviews: row.GoogleReviews.Int32,
	}}
	if row.ReviewComment.Valid {
		r.Comment = &row.ReviewComment.String
	}
	if row.LogoAssetID.Valid {
		r.Logo = &row.LogoAssetID.UUID
	}
	if row.CoverAssetID.Valid {
		r.Cover = &row.CoverAssetID.UUID
	}
	return r
}

// Read returns the branding page of rid for a member of it, or of the team
// (internal).
func (s *Service) Read(ctx context.Context, rid, user uuid.UUID, internal bool) (Page, error) {
	var out Page
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		q := store.New(tx)
		rows, err := q.ListTemplates(ctx)
		if err != nil {
			return fmt.Errorf("read the designs: %w", err)
		}
		for _, r := range rows {
			out.Templates = append(out.Templates, Template{Key: r.Key, Name: r.Name})
		}
		if out.DisplayName, err = q.DisplayName(ctx, rid); err != nil {
			return fmt.Errorf("read the restaurant: %w", err)
		}
		if out.Onboarding, err = teamchange.State(ctx, tx, rid); err != nil {
			return err
		}
		if out.Shown, err = Shown(ctx, tx, rid); err != nil {
			return err
		}
		before, err := ticked(ctx, tx, rid, out.Shown, stateOf(internal, out.Onboarding == teamchange.OnboardingEnded))
		if err != nil {
			return err
		}
		for _, id := range []*uuid.UUID{before.Logo, before.Cover} {
			if id != nil {
				out.Ticked = append(out.Ticked, *id)
			}
		}
		return nil
	})
	return out, err
}

// stateOf is the state of a version that a restaurant's member or the team
// (internal) saves: the team's waits during onboarding.
func stateOf(internal, ended bool) string {
	if internal && !ended {
		return StateWaiting
	}
	return StateApproved
}

// ticked returns the content whose logo and cover a Save into state needs no
// tick for. The team's tick on a waiting version is not the restaurant's: a Save
// that goes live counts only what is approved.
func ticked(ctx context.Context, tx pgx.Tx, rid uuid.UUID, shown *Revision, state string) (Content, error) {
	before := shown
	if state == StateApproved && shown != nil && shown.State != StateApproved {
		var err error
		if before, err = Approved(ctx, tx, rid); err != nil {
			return Content{}, err
		}
	}
	if before == nil {
		return Content{}, nil
	}
	return before.Content, nil
}

// Save saves the whole branding of rid as a and returns the version it shows
// afterwards. A restaurant's save is live at once, as is the team's after
// onboarding, which needs the restaurant's request; the team's save during
// onboarding waits for the restaurant's approval. A save that changes nothing
// stores nothing.
func (s *Service) Save(ctx context.Context, rid uuid.UUID, a teamchange.Actor, in SaveInput) (Revision, error) {
	c, err := Validate(in.Content)
	if err != nil {
		return Revision{}, err
	}
	a.Notify = s.Notifier
	now := s.now()
	var out Revision
	err = db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: a.UserID}, func(tx pgx.Tx) error {
		// The gate locks the restaurant first: two saves come one after the other.
		pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, now)
		if err != nil {
			return err
		}
		shown, err := Shown(ctx, tx, rid)
		if err != nil {
			return err
		}
		if (shown == nil) != (in.Replaces == nil) || (shown != nil && *in.Replaces != shown.ID) {
			return errChanged
		}
		state := stateOf(a.Internal, pass.Ended)
		before, err := ticked(ctx, tx, rid, shown, state)
		if err != nil {
			return err
		}
		if err := checkPictures(ctx, tx, rid, before, c, in.Confirmed, a.Internal || in.MayApprovePictures); err != nil {
			return err
		}
		if shown != nil && shown.State == state && shown.SHA256 == c.Hash() {
			out = *shown
			return nil
		}
		var ended []uuid.UUID
		var event uuid.UUID
		if out, ended, event, err = write(ctx, tx, rid, a, pass, shown, c, state, now); err != nil {
			return err
		}
		if err := s.AfterSave(ctx, tx, rid, out, ended, now); err != nil {
			return err
		}
		return s.Live.Changed(ctx, tx, rid, livemenu.Change{Kind: livemenu.KindSave, Actor: a, Request: pass.Request, EventID: event}, now)
	})
	if err != nil {
		return Revision{}, err
	}
	return out, nil
}

// checkPictures refuses a logo or cover that is not a checked upload of that
// purpose of the restaurant, and a new one that is not confirmed or that the
// person may not approve. A picture of before is kept as it is.
func checkPictures(ctx context.Context, tx pgx.Tx, rid uuid.UUID, before, c Content, confirmed, may bool) error {
	bad := map[string]string{}
	for _, p := range []struct {
		field    string
		now, was *uuid.UUID
	}{{media.PurposeLogo, c.Logo, before.Logo}, {media.PurposeCover, c.Cover, before.Cover}} {
		if p.now == nil || (p.was != nil && *p.was == *p.now) {
			continue
		}
		if !may {
			return errPictureCapability
		}
		checked, err := media.CheckedAssets(ctx, tx, rid, []uuid.UUID{*p.now}, p.field)
		if err != nil {
			return err
		}
		if _, ok := checked[*p.now]; !ok {
			bad[p.field] = "not_ready"
		}
		if !confirmed {
			bad["confirmed"] = "required"
		}
	}
	if len(bad) > 0 {
		return apperr.Invalid("validation", bad)
	}
	return nil
}

// write stores c as the next version of rid in state, ends the versions it
// replaces, and when it is approved makes it the live one. It returns the new
// version, the IDs of the ended ones and the event that records it.
func write(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, shown *Revision,
	c Content, state string, now time.Time) (Revision, []uuid.UUID, uuid.UUID, error) {
	q := store.New(tx)
	before := Content{Template: TemplateEmber, Effects: true}
	if shown != nil {
		before = shown.Content
	} else {
		name, err := q.DisplayName(ctx, rid)
		if err != nil {
			return Revision{}, nil, uuid.Nil, fmt.Errorf("read the restaurant: %w", err)
		}
		before.DisplayName = name
	}
	last, err := q.LastRevisionNo(ctx, rid)
	if err != nil {
		return Revision{}, nil, uuid.Nil, fmt.Errorf("read the last version: %w", err)
	}
	ends := []string{StateWaiting, StateChangesRequested}
	if state == StateApproved {
		ends = append(ends, StateApproved)
	}
	ended, err := q.SupersedeRevisions(ctx, store.SupersedeRevisionsParams{RestaurantID: rid, States: ends})
	if err != nil {
		return Revision{}, nil, uuid.Nil, fmt.Errorf("end the earlier versions: %w", err)
	}
	for _, old := range ended {
		if err := recordState(ctx, tx, rid, old.ID, old.State, StateSuperseded); err != nil {
			return Revision{}, nil, uuid.Nil, err
		}
	}
	replaced := make([]uuid.UUID, len(ended))
	for i, old := range ended {
		replaced[i] = old.ID
	}
	out := Revision{ID: ids.New(), No: last + 1, State: state, Content: c, SHA256: c.Hash()}
	row := store.InsertRevisionParams{
		ID: out.ID, RestaurantID: rid, RevisionNo: out.No, TemplateKey: c.Template, DisplayName: c.DisplayName,
		SloganEn: text(c.Slogan), DescriptionEn: text(c.Description),
		MainColour: text(c.MainColour), AccentColour: text(c.AccentColour), Effects: c.Effects,
		LogoAssetID: nullID(c.Logo), CoverAssetID: nullID(c.Cover),
		GoogleRating: c.GoogleRating, GoogleReviews: pgtype.Int4{Int32: c.GoogleReviews, Valid: c.GoogleReviews > 0},
		ContentSha256: out.SHA256[:], State: state, CreatedBy: a.UserID, CreatedAt: ts(now),
	}
	if state == StateApproved {
		row.ConfirmedBy, row.ConfirmedAt = uuid.NullUUID{UUID: a.UserID, Valid: true}, ts(now)
		row.ConfirmedVia = text("in_app")
		if a.Internal {
			row.ConfirmedVia = text("change_request")
		}
	}
	if err := q.InsertRevision(ctx, row); err != nil {
		return Revision{}, nil, uuid.Nil, fmt.Errorf("record the branding: %w", err)
	}
	changed := ChangedFields(before, c)
	event, err := audit.Record(ctx, tx, audit.Event{Name: "branding_revision.created", RestaurantID: rid,
		TargetType: targetType, TargetID: out.ID,
		Payload: map[string]any{"revision_no": out.No, "fields_changed": changed}})
	if err != nil {
		return Revision{}, nil, uuid.Nil, err
	}
	if state == StateApproved {
		if err := publish(ctx, tx, rid, a, pass, out, now); err != nil {
			return Revision{}, nil, uuid.Nil, err
		}
	}
	return out, replaced, event, pass.Tell(ctx, tx, rid, a, teamchange.Change{Kind: teamchange.KindBranding, SubjectType: "restaurant",
		SubjectID: rid, EventID: event, Detail: teamchange.Detail{Fields: changed}}, now)
}

// publish makes the approved version the restaurant's and records who allowed
// it: the restaurant's own save, or the team's on the restaurant's request.
func publish(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, r Revision,
	now time.Time) error {
	q := store.New(tx)
	if err := q.SetApprovedRevision(ctx, store.SetApprovedRevisionParams{
		ID: rid, RevisionID: r.ID, DisplayName: r.DisplayName, Now: ts(now)}); err != nil {
		return fmt.Errorf("make the branding live: %w", err)
	}
	capacity, request := capacityApprover, any(nil)
	var requestID uuid.NullUUID
	if a.Internal {
		if pass.Request == nil {
			return fmt.Errorf("branding: the team approves only on a request of the restaurant")
		}
		capacity, request = capacityOnRequest, pass.Request.String()
		requestID = uuid.NullUUID{UUID: *pass.Request, Valid: true}
	}
	id := ids.New()
	if err := q.InsertApproval(ctx, store.InsertApprovalParams{
		ID: id, RestaurantID: rid, TargetID: r.ID, TargetContentSha256: r.SHA256[:], ApproverUserID: a.UserID,
		ApproverCapacity: capacity, Channel: channelSave, Now: ts(now), ChangeRequestID: requestID}); err != nil {
		return fmt.Errorf("record the approval: %w", err)
	}
	return recordApproval(ctx, tx, rid, approval{id: id, target: r.ID, sha256: r.SHA256, approver: a.UserID,
		capacity: capacity, channel: channelSave, changeRequest: request}, now)
}

// approval is one approval of a version, as approval.recorded names it.
type approval struct {
	id, target             uuid.UUID
	sha256                 [32]byte
	approver               uuid.UUID
	capacity, channel      string
	changeRequest, request any // a string when there is one
	seconds                any // since the request was sent
}

func recordApproval(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a approval, now time.Time) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: "approval.recorded", RestaurantID: rid,
		TargetType: targetType, TargetID: a.target,
		Payload: map[string]any{
			"approval_id": a.id.String(), "target_type": targetType, "target_id": a.target.String(),
			"target_content_sha256": fmt.Sprintf("%x", a.sha256), "approver_user_id": a.approver.String(),
			"approver_capacity": a.capacity, "channel": a.channel,
			"approved_at": now.UTC().Format(time.RFC3339), "recorded_by_user_id": nil, "evidence_asset_id": nil,
			"evidence_method": nil, "agreed_by_user_id": nil, "review_request_id": a.request, "seconds_since_sent": a.seconds,
			"change_request_id": a.changeRequest}})
	return err
}

// Picture returns a link that reads the small picture of a logo or cover of the
// restaurant for pictureTTL: the narrowest of at least width, else the widest.
func (s *Service) Picture(ctx context.Context, rid, user, asset uuid.UUID, width int) (string, error) {
	var key string
	err := db.InRestaurantTx(ctx, s.Pool, db.Scope{RestaurantID: rid, UserID: user}, func(tx pgx.Tx) error {
		id, err := store.New(tx).PictureAsset(ctx, store.PictureAssetParams{RestaurantID: rid, ID: asset})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoPicture
		}
		if err != nil {
			return fmt.Errorf("read the picture %s: %w", asset, err)
		}
		key, err = media.RenditionKey(ctx, tx, rid, id, width)
		if errors.Is(err, media.ErrNoObject) {
			return errNoPicture
		}
		return err
	})
	if err != nil {
		return "", err
	}
	if s.Storage == nil {
		return "", errors.New("object storage is not configured (MENULY_S3_BUCKET)")
	}
	return s.Storage.PresignView(ctx, key, pictureTTL)
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func ts(t time.Time) pgtype.Timestamptz { return pgtype.Timestamptz{Time: t, Valid: true} }

func nullID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}
