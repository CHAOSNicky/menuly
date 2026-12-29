package tenancy

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy/store"
)

// Limits and sets of the restaurant endpoints.
const (
	// MaxDisplayNameLength is the column's limit, in characters.
	MaxDisplayNameLength = 120
	// MaxSearchLength bounds the list's text filter, in characters.
	MaxSearchLength = 100
	// PageSize is the number of restaurants on a page of the team's list.
	PageSize = 50
	// defaultKind is the kind of a new restaurant (doc 09 §4.3, D-105).
	defaultKind = "test"
)

// restaurantKinds are the values of restaurants.kind.
var restaurantKinds = []string{"pilot", "test", "demo", "internal"}

// ErrInvalidFilter means a list filter or cursor is malformed.
var ErrInvalidFilter = errors.New("tenancy: invalid list filter")

var (
	errRestaurantNotFound = apperr.New(apperr.NotFound, "not_found", "No such restaurant.")
	errRestaurantVersion  = apperr.New(apperr.Conflict, "version_conflict", "The restaurant changed since it was read; reload and try again.")
)

// Restaurants creates and changes restaurants for the Menuly team and keeps
// their contact details. Every method runs in one transaction as app_tenant
// with the restaurant's scope (db.InRestaurantTx) and records its event in
// that transaction; the list, which spans restaurants, reads through the
// internal_read policies of the team member's access mode (D-08).
type Restaurants struct {
	Pool *pgxpool.Pool // app_tenant
	// Members invites the Owner of a new restaurant, in the creating
	// transaction.
	Members *Members
	Now     func() time.Time
	Live    livemenu.Hook // renders the live menu again after a change of the address; required
	// Notifier is the email that tells the Owner of the team's changes; nil: none.
	Notifier teamchange.Notifier
}

func (r *Restaurants) now() time.Time {
	if r.Now != nil {
		return r.Now()
	}
	return time.Now()
}

// invalid is a 422 with one field code.
func invalid(field, code string) error {
	return apperr.Invalid("validation", map[string]string{field: code})
}

// fieldError turns a slug error into a field error; any other error comes back.
func slugFieldError(err error) error {
	switch {
	case errors.Is(err, ErrSlugInvalid):
		return invalid("slug", "slug_invalid")
	case errors.Is(err, ErrSlugReserved):
		return invalid("slug", "slug_reserved")
	case errors.Is(err, ErrSlugTaken):
		return invalid("slug", "slug_taken")
	case errors.Is(err, ErrSlugUnchanged):
		return invalid("slug", "slug_unchanged")
	}
	return err
}

func validKind(k string) bool { return slices.Contains(restaurantKinds, k) }

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

func uuidPtr(n uuid.NullUUID) *uuid.UUID {
	if !n.Valid {
		return nil
	}
	id := n.UUID
	return &id
}

// idText is a user ID for an event payload: the text, or nil for none.
func idText(id *uuid.UUID) any {
	if id == nil {
		return nil
	}
	return id.String()
}

func text(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

// CreateInput is a new restaurant.
type CreateInput struct {
	DisplayName string
	Slug        string
	Kind        string // empty: test
	AssignedTo  *uuid.UUID
	Profile     ProfileInput
	// Owner, when set, is invited as the restaurant's Owner in the same
	// transaction.
	Owner *OwnerInput
}

// OwnerInput is the person invited as a new restaurant's Owner.
type OwnerInput struct {
	Email    string
	FullName string
	Locale   *string // the language of the email, nil when none was picked
}

// Created is what Create made.
type Created struct {
	ID      uuid.UUID
	Slug    string
	Version int32
	// OwnerSuppressed is set when the Owner's email belongs to an internal or
	// a disabled user: the restaurant exists, nothing was invited, and the
	// caller logs the suppression (doc 03 §12).
	OwnerSuppressed bool
}

// Create makes a restaurant with its profile in one transaction scoped to its
// new ID, so no bypass of row-level security is needed, and records
// restaurant.created. The caller (an internal user holding restaurants.create
// and tenancy.slug.change, checked by the handler) is the actor and the
// creator. A name, slug, kind, assignee or contact field that fails its rule
// is a 422 with the field codes; nothing is written then. An Owner is invited
// in the same transaction, so a failing email queue leaves no restaurant.
func (r *Restaurants) Create(ctx context.Context, actor uuid.UUID, in CreateInput) (Created, error) {
	name := strings.TrimSpace(in.DisplayName)
	kind := in.Kind
	if kind == "" {
		kind = defaultKind
	}
	errs := map[string]string{}
	if name == "" || utf8.RuneCountInString(name) > MaxDisplayNameLength || !plainText(name, MaxDisplayNameLength) {
		errs["display_name"] = "display_name_invalid"
	}
	slug, err := ValidateSlug(in.Slug)
	if err != nil {
		errs["slug"] = "slug_invalid"
	}
	if !validKind(kind) {
		errs["kind"] = "kind_invalid"
	}
	profile, profileErrs := validateProfile(in.Profile)
	for f, c := range profileErrs {
		errs[f] = c
	}
	var ownerEmail, ownerName string
	var ownerLocale pgtype.Text
	if in.Owner != nil {
		if r.Members == nil || r.Members.EnqueueAuthEmail == nil {
			return Created{}, errors.New("tenancy: no auth email queue")
		}
		var err error
		if ownerEmail, ownerName, err = validateInvitee(InviteInput{Email: in.Owner.Email, FullName: in.Owner.FullName}); err != nil {
			if errors.Is(err, ErrInvalidName) {
				errs["owner_full_name"] = "invalid"
			} else {
				errs["owner_email"] = "invalid"
			}
		}
		if ownerLocale, err = identity.PickedLocale(in.Owner.Locale); err != nil {
			errs["owner_ui_locale"] = "invalid"
		}
	}
	if len(errs) != 0 {
		return Created{}, apperr.Invalid("validation", errs)
	}

	rid := ids.New()
	suppressed := false
	now := r.now()
	err = db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		if in.AssignedTo != nil {
			if err := r.checkAssignee(ctx, q, *in.AssignedTo); err != nil {
				return err
			}
		}
		if err := q.InsertRestaurant(ctx, store.InsertRestaurantParams{ID: rid, Slug: slug, DisplayName: name, Kind: kind,
			AssignedTo: nullUUID(in.AssignedTo), CreatedBy: uuid.NullUUID{UUID: actor, Valid: true}}); err != nil {
			return slugFieldError(slugError(err))
		}
		if _, err := q.InsertProfile(ctx, profileParams(rid, profile, now)); err != nil {
			return fmt.Errorf("insert profile: %w", err)
		}
		if _, err := audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "restaurant.created", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"slug": slug, "kind": kind}}); err != nil {
			return err
		}
		if in.Owner == nil {
			return nil
		}
		inv, err := r.Members.inviteIn(ctx, tx, rid, actor, ownerEmail, ownerName, ownerRoleKey, ownerLocale, true)
		suppressed = inv.Suppressed
		return err
	})
	if err != nil {
		return Created{}, err
	}
	return Created{ID: rid, Slug: slug, Version: 1, OwnerSuppressed: suppressed}, nil
}

func profileParams(rid uuid.UUID, p ProfileInput, now time.Time) store.InsertProfileParams {
	return store.InsertProfileParams{RestaurantID: rid, Phone: text(p.Phone), Whatsapp: text(p.WhatsApp), Email: text(p.Email),
		AddressLine1: text(p.AddressLine1), AddressLine2: text(p.AddressLine2), Locality: text(p.Locality), City: p.City,
		Pincode: text(p.Pincode), MapsUrl: text(p.MapsURL), Now: ts(now)}
}

// checkAssignee refuses a user who is not an active internal user holding
// restaurants.access_all (D-40).
func (r *Restaurants) checkAssignee(ctx context.Context, q *store.Queries, user uuid.UUID) error {
	ok, err := q.AssigneeEligible(ctx, store.AssigneeEligibleParams{UserID: user, Capability: string(authz.RestaurantsAccessAll)})
	if err != nil {
		return fmt.Errorf("check assignee: %w", err)
	}
	if !ok {
		return invalid("assigned_to", "assignee_invalid")
	}
	return nil
}

// AssigneeChange is a change of the assignee: Set says whether the request
// named the field; ID nil clears it.
type AssigneeChange struct {
	Set bool
	ID  *uuid.UUID
}

// DetailsInput is a change of a restaurant's kind or assignee. DisplayName is
// refused: it is governed like branding (D-105) and has no change in T6.
type DetailsInput struct {
	Kind        *string
	AssignedTo  AssigneeChange
	DisplayName *string
	Version     int32
}

// UpdateDetails changes the kind and the assignee, each only when it differs,
// and returns the restaurant's version afterwards. A request that changes
// nothing succeeds with the current version, no event and no version bump. A
// stale version is a conflict.
func (r *Restaurants) UpdateDetails(ctx context.Context, rid, actor uuid.UUID, in DetailsInput) (int32, error) {
	errs := map[string]string{}
	if in.DisplayName != nil {
		errs["display_name"] = "field_not_editable"
	}
	if in.Kind != nil && !validKind(*in.Kind) {
		errs["kind"] = "kind_invalid"
	}
	if len(errs) != 0 {
		return 0, apperr.Invalid("validation", errs)
	}
	now := r.now()
	version := in.Version
	err := db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := r.lock(ctx, q, rid, in.Version)
		if err != nil {
			return err
		}
		kind, assignee := cur.Kind, uuidPtr(cur.AssignedTo)
		if in.Kind != nil {
			kind = *in.Kind
		}
		if in.AssignedTo.Set {
			assignee = in.AssignedTo.ID
		}
		kindChanged := kind != cur.Kind
		assigneeChanged := !sameUser(assignee, uuidPtr(cur.AssignedTo))
		if !kindChanged && !assigneeChanged {
			return nil
		}
		if assigneeChanged && assignee != nil {
			if err := r.checkAssignee(ctx, q, *assignee); err != nil {
				return err
			}
		}
		n, err := q.UpdateRestaurantDetails(ctx, store.UpdateRestaurantDetailsParams{Kind: kind, AssignedTo: nullUUID(assignee),
			Now: ts(now), ID: rid, Version: in.Version})
		if err != nil {
			return fmt.Errorf("update restaurant: %w", err)
		}
		if n != 1 {
			return errRestaurantVersion
		}
		version = in.Version + 1
		actx := audit.WithActor(ctx, actorOf(ctx, actor))
		if kindChanged {
			if _, err := audit.Record(actx, tx, audit.Event{Name: "restaurant.kind_changed", RestaurantID: rid, TargetType: "restaurant",
				TargetID: rid, Payload: map[string]any{"from": cur.Kind, "to": kind}}); err != nil {
				return err
			}
		}
		if assigneeChanged {
			if _, err := audit.Record(actx, tx, audit.Event{Name: "restaurant.assignee_changed", RestaurantID: rid, TargetType: "restaurant",
				TargetID: rid, Payload: map[string]any{"from": idText(uuidPtr(cur.AssignedTo)), "to": idText(assignee)}}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return version, nil
}

func sameUser(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// lock loads the restaurant for an update and checks the version the caller
// read.
func (r *Restaurants) lock(ctx context.Context, q *store.Queries, rid uuid.UUID, version int32) (store.RestaurantForUpdateRow, error) {
	cur, err := q.RestaurantForUpdate(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.RestaurantForUpdateRow{}, errRestaurantNotFound
	}
	if err != nil {
		return store.RestaurantForUpdateRow{}, fmt.Errorf("load restaurant: %w", err)
	}
	if cur.Version != version {
		return store.RestaurantForUpdateRow{}, errRestaurantVersion
	}
	return cur, nil
}

// ChangeSlug gives the restaurant a new slug and retires the old one for good
// (D-02) in one transaction, and records restaurant.slug_changed. The slug
// must pass ValidateSlug and be neither reserved nor held now or ever by any
// restaurant, the restaurant's own retired slugs included; a change to the
// current slug is slug_unchanged. It returns the restaurant's new version.
func (r *Restaurants) ChangeSlug(ctx context.Context, rid, actor uuid.UUID, slug string, version int32) (int32, error) {
	clean, err := ValidateSlug(slug)
	if err != nil {
		return 0, slugFieldError(err)
	}
	now := r.now()
	err = db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		cur, err := r.lock(ctx, q, rid, version)
		if err != nil {
			return err
		}
		if cur.Slug == clean {
			return slugFieldError(ErrSlugUnchanged)
		}
		if err := q.InsertSlugHistory(ctx, store.InsertSlugHistoryParams{RestaurantID: rid, Slug: cur.Slug, RetiredAt: ts(now)}); err != nil {
			return slugFieldError(slugError(err))
		}
		n, err := q.UpdateRestaurantSlug(ctx, store.UpdateRestaurantSlugParams{Slug: clean, Now: ts(now), ID: rid, Version: version})
		if err != nil {
			return slugFieldError(slugError(err))
		}
		if n != 1 {
			return errRestaurantVersion
		}
		_, err = audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "restaurant.slug_changed", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"from": cur.Slug, "to": clean}})
		return err
	})
	if err != nil {
		return 0, err
	}
	return version + 1, nil
}

// Profile is a restaurant's contact details as stored: nil is not set.
// Version is 0 for a restaurant that has none saved yet.
type Profile struct {
	Phone, WhatsApp, Email               *string
	AddressLine1, AddressLine2, Locality *string
	City                                 string
	Pincode, MapsURL                     *string
	Version                              int32
}

func ptr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func str(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func profileOf(row store.GetProfileRow) Profile {
	return Profile{Phone: ptr(row.Phone), WhatsApp: ptr(row.Whatsapp), Email: ptr(row.Email), AddressLine1: ptr(row.AddressLine1),
		AddressLine2: ptr(row.AddressLine2), Locality: ptr(row.Locality), City: row.City, Pincode: ptr(row.Pincode),
		MapsURL: ptr(row.MapsUrl), Version: row.Version}
}

// input is the profile as ProfileInput.
func (p Profile) input() ProfileInput {
	return ProfileInput{Phone: str(p.Phone), WhatsApp: str(p.WhatsApp), Email: str(p.Email), AddressLine1: str(p.AddressLine1),
		AddressLine2: str(p.AddressLine2), Locality: str(p.Locality), City: p.City, Pincode: str(p.Pincode), MapsURL: str(p.MapsURL)}
}

// emptyProfile is what a restaurant without a saved profile shows.
var emptyProfile = Profile{City: defaultCity}

func loadProfile(ctx context.Context, q *store.Queries, rid uuid.UUID) (Profile, error) {
	row, err := q.GetProfile(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return emptyProfile, nil
	}
	if err != nil {
		return Profile{}, fmt.Errorf("load profile: %w", err)
	}
	return profileOf(row), nil
}

// Profile returns the restaurant's contact details.
func (r *Restaurants) Profile(ctx context.Context, rid, actor uuid.UUID) (Profile, error) {
	var out Profile
	err := db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) (err error) {
		out, err = loadProfile(ctx, store.New(tx), rid)
		return err
	})
	return out, err
}

// UpdateProfile replaces the restaurant's contact details with in and returns
// the profile's version afterwards. version is the one read (0 when none was
// saved); a stale one is a conflict. A save that changes nothing succeeds with
// the current version and no event. profile.updated lists the names of the
// changed fields only, never a value (doc 03 §10). The actor is the user of
// the request, a restaurant user or an internal one, as the route says. A diner
// reads and orders by these details, so the team's save follows the rule of
// every other change of the team: after onboarding it needs the restaurant's
// recorded request, and the Owner is told (D-101 (c), D-144).
func (r *Restaurants) UpdateProfile(ctx context.Context, rid uuid.UUID, a teamchange.Actor, in ProfileInput, version int32) (int32, error) {
	clean, errs := validateProfile(in)
	if len(errs) != 0 {
		return 0, apperr.Invalid("validation", errs)
	}
	now := r.now()
	newVersion := version
	actor := a.UserID
	a.Notify = r.Notifier
	err := db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		// The gate locks the restaurant row first; an unknown restaurant ends here.
		pass, err := teamchange.Gate(ctx, tx, rid, a, teamchange.Op{UpdatesRestaurant: true}, now)
		if errors.Is(err, pgx.ErrNoRows) {
			return errRestaurantNotFound
		} else if err != nil {
			return err
		}
		var changed []string
		cur, err := q.ProfileForUpdate(ctx, rid)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if version != 0 {
				return errRestaurantVersion
			}
			n, err := q.InsertProfile(ctx, profileParams(rid, clean, now))
			if err != nil {
				return fmt.Errorf("insert profile: %w", err)
			}
			if n != 1 {
				return errRestaurantVersion
			}
			changed = changedFields(ProfileInput{}, clean)
			newVersion = 1
		case err != nil:
			return fmt.Errorf("load profile: %w", err)
		default:
			if cur.Version != version {
				return errRestaurantVersion
			}
			old := profileOf(store.GetProfileRow(cur)).input()
			if changed = changedFields(old, clean); len(changed) == 0 {
				return nil
			}
			n, err := q.UpdateProfile(ctx, store.UpdateProfileParams{RestaurantID: rid, Phone: text(clean.Phone), Whatsapp: text(clean.WhatsApp),
				Email: text(clean.Email), AddressLine1: text(clean.AddressLine1), AddressLine2: text(clean.AddressLine2), Locality: text(clean.Locality),
				City: clean.City, Pincode: text(clean.Pincode), MapsUrl: text(clean.MapsURL), Now: ts(now), Version: version})
			if err != nil {
				return fmt.Errorf("update profile: %w", err)
			}
			if n != 1 {
				return errRestaurantVersion
			}
			newVersion = version + 1
		}
		event, err := audit.Record(audit.WithActor(ctx, actorOf(ctx, actor)), tx, audit.Event{Name: "profile.updated", RestaurantID: rid,
			TargetType: "restaurant", TargetID: rid, Payload: map[string]any{"fields_changed": changed}})
		if err != nil {
			return err
		}
		if err := pass.Tell(ctx, tx, rid, a, teamchange.Change{Kind: teamchange.KindContacts, SubjectType: "restaurant",
			SubjectID: rid, EventID: event, Detail: teamchange.Detail{Fields: changed}}, now); err != nil {
			return err
		}
		// The address a diner reads is rendered from the profile, not held by a
		// version.
		return r.Live.Changed(ctx, tx, rid,
			livemenu.Change{Kind: livemenu.KindFast, Actor: a, Request: pass.Request, EventID: event}, now)
	})
	if err != nil {
		return 0, err
	}
	return newVersion, nil
}

// RestaurantSummary is a restaurant as the team's list shows it.
type RestaurantSummary struct {
	ID              uuid.UUID
	DisplayName     string
	Slug            string
	Kind            string
	Status          string
	DashboardAccess string
	AssignedTo      *uuid.UUID
	CreatedAt       time.Time
}

// RetiredSlug is a slug a restaurant no longer uses.
type RetiredSlug struct {
	Slug      string
	RetiredAt time.Time
}

// RestaurantDetail is a restaurant with its assignee's name, its retired
// slugs and its contact details.
type RestaurantDetail struct {
	RestaurantSummary
	AssigneeName *string
	Version      int32
	SlugHistory  []RetiredSlug
	Profile      Profile
}

// summaryOf loads the restaurant row with its assignee's name.
func summaryOf(ctx context.Context, q *store.Queries, rid uuid.UUID) (RestaurantDetail, error) {
	row, err := q.RestaurantDetail(ctx, rid)
	if errors.Is(err, pgx.ErrNoRows) {
		return RestaurantDetail{}, errRestaurantNotFound
	}
	if err != nil {
		return RestaurantDetail{}, fmt.Errorf("load restaurant: %w", err)
	}
	return RestaurantDetail{RestaurantSummary: RestaurantSummary{ID: row.ID, DisplayName: row.DisplayName, Slug: row.Slug, Kind: row.Kind,
		Status: row.Status, DashboardAccess: row.DashboardAccess, AssignedTo: uuidPtr(row.AssignedTo), CreatedAt: row.CreatedAt.Time},
		AssigneeName: ptr(row.AssigneeName), Version: row.Version}, nil
}

// Summary returns the restaurant row alone, for the restaurant dashboard. An
// unknown restaurant, or one the caller's scope does not show, is not found.
func (r *Restaurants) Summary(ctx context.Context, rid, actor uuid.UUID) (RestaurantSummary, error) {
	var out RestaurantDetail
	err := db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) (err error) {
		out, err = summaryOf(ctx, store.New(tx), rid)
		return err
	})
	return out.RestaurantSummary, err
}

// Get returns the restaurant with its slug history and profile for the team.
func (r *Restaurants) Get(ctx context.Context, rid, actor uuid.UUID) (RestaurantDetail, error) {
	var out RestaurantDetail
	err := db.InRestaurantTx(ctx, r.Pool, db.Scope{RestaurantID: rid, UserID: actor}, func(tx pgx.Tx) error {
		q := store.New(tx)
		var err error
		if out, err = summaryOf(ctx, q, rid); err != nil {
			return err
		}
		hist, err := q.SlugHistory(ctx, rid)
		if err != nil {
			return fmt.Errorf("load slug history: %w", err)
		}
		for _, h := range hist {
			out.SlugHistory = append(out.SlugHistory, RetiredSlug{Slug: h.Slug, RetiredAt: h.RetiredAt.Time})
		}
		out.Profile, err = loadProfile(ctx, q, rid)
		return err
	})
	return out, err
}

// ListFilter selects the team's list. Assignee is "", "none" or a user ID
// (the handler turns "me" into the caller's ID).
type ListFilter struct {
	Kind     string
	Assignee string
	Q        string
	Cursor   string
}

// List returns one page of restaurants, newest first, those the caller's
// access mode shows (D-08), with the cursor of the next page or "". A
// malformed filter or cursor is ErrInvalidFilter.
func (r *Restaurants) List(ctx context.Context, actor uuid.UUID, f ListFilter) ([]RestaurantSummary, string, error) {
	p := store.ListRestaurantsParams{Kind: f.Kind, PageSize: PageSize + 1}
	if f.Kind != "" && !validKind(f.Kind) {
		return nil, "", ErrInvalidFilter
	}
	switch f.Assignee {
	case "":
	case "none":
		p.AssigneeFilter = "none"
	default:
		id, err := uuid.Parse(f.Assignee)
		if err != nil || id == uuid.Nil {
			return nil, "", ErrInvalidFilter
		}
		p.AssigneeFilter, p.AssigneeID = "id", id
	}
	if !utf8.ValidString(f.Q) || utf8.RuneCountInString(f.Q) > MaxSearchLength {
		return nil, "", ErrInvalidFilter
	}
	p.Q = likeEscape(strings.ToLower(strings.TrimSpace(f.Q)))
	if f.Cursor != "" {
		at, id, err := httpx.DecodeCursor(f.Cursor)
		if err != nil {
			return nil, "", ErrInvalidFilter
		}
		p.HasCursor, p.CursorAt, p.CursorID = true, ts(at), id
	}

	var mode string
	if err := db.InTenantTx(ctx, r.Pool, db.Scope{UserID: actor}, func(tx pgx.Tx) (err error) {
		mode, err = store.New(tx).InternalAccessMode(ctx)
		return err
	}); err != nil {
		return nil, "", fmt.Errorf("load internal access mode: %w", err)
	}
	var rows []store.ListRestaurantsRow
	if err := db.InTenantTx(ctx, r.Pool, db.Scope{UserID: actor, InternalAccess: mode}, func(tx pgx.Tx) (err error) {
		rows, err = store.New(tx).ListRestaurants(ctx, p)
		return err
	}); err != nil {
		return nil, "", fmt.Errorf("list restaurants: %w", err)
	}
	next := ""
	if len(rows) > PageSize {
		rows = rows[:PageSize]
		last := rows[len(rows)-1]
		next = httpx.EncodeCursor(last.CreatedAt.Time, last.ID)
	}
	out := make([]RestaurantSummary, 0, len(rows))
	for _, row := range rows {
		out = append(out, RestaurantSummary{ID: row.ID, DisplayName: row.DisplayName, Slug: row.Slug, Kind: row.Kind, Status: row.Status,
			DashboardAccess: row.DashboardAccess, AssignedTo: uuidPtr(row.AssignedTo), CreatedAt: row.CreatedAt.Time})
	}
	return out, next, nil
}

// likeEscape makes s literal text in a LIKE pattern (backslash escapes).
func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// Assignee is a Menuly team member a restaurant can be assigned to.
type Assignee struct {
	ID       uuid.UUID
	FullName string
}

// Assignees lists the active internal users who hold restaurants.access_all
// (D-40), for the picker. The internal-user list is the Platform Owner's
// alone, so the picker has its own.
func (r *Restaurants) Assignees(ctx context.Context, actor uuid.UUID) ([]Assignee, error) {
	var out []Assignee
	err := db.InTenantTx(ctx, r.Pool, db.Scope{UserID: actor}, func(tx pgx.Tx) error {
		rows, err := store.New(tx).ListAssignees(ctx, string(authz.RestaurantsAccessAll))
		if err != nil {
			return fmt.Errorf("list assignees: %w", err)
		}
		for _, row := range rows {
			out = append(out, Assignee{ID: row.ID, FullName: row.FullName})
		}
		return nil
	})
	return out, err
}
