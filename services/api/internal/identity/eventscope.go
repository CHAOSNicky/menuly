package identity

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/identity/store"
)

// scope is what decides where a user's auth events go: the active
// memberships of a restaurant user, the internal roles of an internal user.
type scope struct {
	internal    bool
	memberships []store.ActiveMembershipsRow
	roles       []store.InternalRolesRow
}

// closed reports a restaurant user whose every active membership belongs to a
// restaurant with closed dashboard access (D-04, D-31). A user without an
// active membership is not closed out.
func (s scope) closed() bool {
	return !s.internal && len(s.memberships) > 0 &&
		!slices.ContainsFunc(s.memberships, func(m store.ActiveMembershipsRow) bool { return m.DashboardAccess != "none" })
}

// loadScope reads the user's memberships (through self_read and member_read)
// or internal roles; tx has app.user_id set.
func (h *AuthHandlers) loadScope(ctx context.Context, tx pgx.Tx, userID uuid.UUID) (scope, error) {
	q := store.New(tx)
	if h.App == AppAdmin {
		roles, err := q.InternalRoles(ctx, userID)
		if err != nil {
			return scope{}, fmt.Errorf("load internal roles: %w", err)
		}
		return scope{internal: true, roles: roles}, nil
	}
	ms, err := q.ActiveMemberships(ctx, userID)
	if err != nil {
		return scope{}, fmt.Errorf("load memberships: %w", err)
	}
	return scope{memberships: ms}, nil
}

// record writes an auth event in the user's scope (doc 09 §4.4, "A (platform
// when internal)"): one platform event for an internal user; one tenant event
// per active membership for a restaurant user, acting in that membership's
// role; a platform event for a restaurant user with no active membership.
func (h *AuthHandlers) record(ctx context.Context, tx pgx.Tx, sc scope, e audit.Event) error {
	return h.recordAs(ctx, tx, sc, e, nil)
}

// recordPlatform writes e as a platform event (no restaurant), acting in the
// first internal role of the scope, if it has one.
func recordPlatform(ctx context.Context, tx pgx.Tx, sc scope, e audit.Event) error {
	actor, _ := audit.ActorFrom(ctx)
	if len(sc.roles) > 0 {
		actor.Role = sc.roles[0].Key
	}
	_, err := audit.Record(audit.WithActor(ctx, actor), tx, e)
	return err
}

// recordAs is record with a payload per event, built from the role the event
// acts in ("" when the user has none); a nil payload keeps e.Payload.
func (h *AuthHandlers) recordAs(ctx context.Context, tx pgx.Tx, sc scope, e audit.Event, payload func(role string) any) error {
	return recordScoped(ctx, tx, sc, e, payload)
}

// RecordInvitationEvent records user.invited or user.invitation_accepted. The
// registry accepts either scope for both (doc 09 §4.4), so the caller states
// whose invitation it is: for a restaurant user ("restaurant") e must carry
// the restaurant and the event is written in its scope, acting in the role of
// the actor in ctx; for an internal user ("internal") e must not carry one
// and the event is a platform event. A mismatch is an error, never a silent
// platform event. tx must run as app_tenant; the restaurant setting it had is
// restored afterwards.
func RecordInvitationEvent(ctx context.Context, tx pgx.Tx, kind string, e audit.Event) error {
	switch {
	case kind == "internal" && e.RestaurantID != uuid.Nil:
		return fmt.Errorf("identity: %s of an internal user must not carry a restaurant", e.Name)
	case kind == "restaurant" && e.RestaurantID == uuid.Nil:
		return fmt.Errorf("identity: %s of a restaurant user needs a restaurant", e.Name)
	case kind != "internal" && kind != "restaurant":
		return fmt.Errorf("identity: %s of a %q user", e.Name, kind)
	}
	if kind == "internal" {
		return recordScoped(ctx, tx, scope{internal: true}, e, nil)
	}
	actor, _ := audit.ActorFrom(ctx)
	sc := scope{memberships: []store.ActiveMembershipsRow{{RestaurantID: e.RestaurantID, Role: actor.Role}}}
	return recordScoped(ctx, tx, sc, e, nil)
}

// recordScoped is recordAs for any caller that holds a scope.
func recordScoped(ctx context.Context, tx pgx.Tx, sc scope, e audit.Event, payload func(role string) any) error {
	actor, _ := audit.ActorFrom(ctx)
	if sc.internal || len(sc.memberships) == 0 {
		if payload != nil {
			role := actor.Role
			if len(sc.roles) > 0 {
				role = sc.roles[0].Key
			}
			e.Payload = payload(role)
		}
		return recordPlatform(ctx, tx, sc, e)
	}
	// The restaurant setting the caller had comes back afterwards: a caller
	// inside a tenant transaction keeps its own scope.
	var prior string
	if err := tx.QueryRow(ctx, `SELECT coalesce(current_setting('app.restaurant_id', true), '')`).Scan(&prior); err != nil {
		return fmt.Errorf("read app.restaurant_id: %w", err)
	}
	for _, m := range sc.memberships {
		if err := setRestaurant(ctx, tx, m.RestaurantID.String()); err != nil {
			return err
		}
		if actor.Kind != "internal" {
			// A restaurant user acts in their role there; a Menuly-team
			// actor (a Platform Owner resetting a factor) keeps their own.
			actor.Role = m.Role
		}
		ev := e
		ev.RestaurantID = m.RestaurantID
		if payload != nil {
			ev.Payload = payload(m.Role)
		}
		if _, err := audit.Record(audit.WithActor(ctx, actor), tx, ev); err != nil {
			return err
		}
	}
	return setRestaurant(ctx, tx, prior)
}

// setRestaurant sets app.restaurant_id for the rest of the transaction, so
// each tenant event passes the audit_logs tenant policy.
func setRestaurant(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `SELECT set_config('app.restaurant_id', $1, true)`, id); err != nil {
		return fmt.Errorf("set app.restaurant_id: %w", err)
	}
	return nil
}
