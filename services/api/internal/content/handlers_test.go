package content_test

// HTTP tests of the revision endpoints (T8 Task 4): the permission matrix of
// both route groups, restaurant isolation, the read-only restaurant, the hash
// format and each route's happy and refused paths. They run the real route
// table against MENULY_TEST_DATABASE_URL and are skipped without it; every
// response is checked against openapi.yaml. The save_and_approve action and the
// menu read are tested in internal/catalog.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

const hxDomain = "menuly.co.in"

// hx is the revision fixtures (apFx) behind the API's real route table.
type hx struct {
	*apFx
	h                     http.Handler
	keys                  identity.Keys
	sessions              *identity.Sessions
	photographer, support uuid.UUID
	logs                  *bytes.Buffer
	notes                 *noteRecorder
}

type hxClient struct {
	user uuid.UUID
	app  identity.App
	raw  string
	csrf string
}

func newHx(t *testing.T) *hx { return newHxWith(t, nil) }

// newHxWith is newHx with notifier as the API's review notifier; nil: the recorder.
func newHxWith(t *testing.T, notifier func(*hx) content.Notifier) *hx {
	t.Helper()
	x := &hx{apFx: newApFx(t), sessions: &identity.Sessions{}, logs: &bytes.Buffer{}, notes: &noteRecorder{},
		keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}
	x.photographer, x.support = x.user("internal"), x.user("internal")
	for user, role := range map[uuid.UUID]string{x.platformOwner: "platform_owner", x.admin: "menuly_admin", x.adminB: "menuly_admin",
		x.photographer: "photographer", x.support: "support"} {
		x.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, user, x.roles[role])
	}
	x.exec(`UPDATE users SET status = 'active'`)
	logger := logging.New(x.logs, "test", "v1")
	var notes content.Notifier = x.notes
	if notifier != nil {
		notes = notifier(x)
	}
	routes, err := httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: hxDomain}, Pools: x.d.Pools,
		Keys: x.keys, Sessions: x.sessions, Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6), ReviewNotifier: notes})
	if err != nil {
		t.Fatal(err)
	}
	x.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)
	return x
}

func (x *hx) session(user uuid.UUID, app identity.App) *hxClient {
	x.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), x.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = x.sessions.Create(context.Background(), tx, user, app, "desktop")
		if err != nil {
			return err
		}
		raw, s, err = x.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		x.t.Fatal(err)
	}
	return &hxClient{user: user, app: app, raw: raw, csrf: identity.CSRFToken(x.keys, s.ID)}
}

func (x *hx) restaurantClient(user uuid.UUID) *hxClient {
	return x.session(user, identity.AppRestaurant)
}
func (x *hx) adminClient(user uuid.UUID) *hxClient { return x.session(user, identity.AppAdmin) }

func hxHost(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + hxDomain
	}
	return "app." + hxDomain
}

// send calls the API as c and checks the response against the contract.
func (x *hx) send(c *hxClient, method, path string, body any) *httptest.ResponseRecorder {
	x.t.Helper()
	return x.sendWith(c, method, path, body, true)
}

// sendWith is send; check says whether the response must be in the contract (a
// route that does not exist is not).
func (x *hx) sendWith(c *hxClient, method, path string, body any, check bool) *httptest.ResponseRecorder {
	x.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			x.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(x.t.Context(), method, path, &buf)
	req.Host = hxHost(c.app)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	req.Header.Set("Origin", "https://"+hxHost(c.app))
	req.Header.Set("X-Menuly-CSRF", c.csrf)
	rec := httptest.NewRecorder()
	x.h.ServeHTTP(rec, req)
	if check {
		openapitest.Check(x.t, req, rec)
	}
	return rec
}

func hxCode(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func hxExpect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, problem string) {
	t.Helper()
	if rec.Code != status || (problem != "" && hxCode(rec) != problem) {
		t.Fatalf("%s: status %d code %q, want %d %q (body %s)", name, rec.Code, hxCode(rec), status, problem, rec.Body.String())
	}
}

func hxFieldErrors(t *testing.T, rec *httptest.ResponseRecorder) map[string]string {
	t.Helper()
	var p struct {
		Errors map[string]string `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p.Errors
}

func hxApp(rid uuid.UUID, tail string) string { return "/api/restaurants/" + rid.String() + tail }
func hxAdmin(rid uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rid.String() + tail
}

func hex(sum [32]byte) string { return fmt.Sprintf("%x", sum) }

// revisionOf makes an item of restaurant rid with a revision by `by` in state
// (draft, internal_review or awaiting_approval; the submission is two hours
// old) and returns the item and the revision.
func (x *hx) revisionOf(rid, by uuid.UUID, internal bool, c content.ItemContent, state string) (uuid.UUID, content.Draft) {
	x.t.Helper()
	ctx := context.Background()
	item := uuid.New()
	tx, err := x.d.Admin.Begin(ctx)
	if err != nil {
		x.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, 1)`, item, rid, x.catOf[rid]); err != nil {
		x.t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, label_custom, amount_paise, sort_order) VALUES ($1, $2, $3, 'Plate', 9000, 0)`,
		uuid.New(), rid, item); err != nil {
		x.t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		x.t.Fatal(err)
	}
	var d content.Draft
	kind := "restaurant"
	if internal {
		kind = "internal"
	}
	actor := audit.WithActor(context.Background(), audit.Actor{Kind: kind, UserID: by})
	err = db.InRestaurantTx(actor, x.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: by}, func(tx pgx.Tx) error {
		if err := lockItem(actor, tx, item); err != nil {
			return err
		}
		var err error
		if d, err = content.CreateDraft(actor, tx, rid, item, content.Editor{UserID: by, Internal: internal}, valid(x.t, c), nil, time.Now()); err != nil {
			return err
		}
		if state != content.StateDraft {
			return content.Submit(actor, tx, rid, d.ID, d.Version, state, time.Now().Add(-2*time.Hour))
		}
		return nil
	})
	if err != nil {
		x.t.Fatalf("revision in %s: %v", state, err)
	}
	return item, d
}

// evidence is valid evidence of the restaurant's agreement an hour ago, as the request sends it.
func hxEvidence(agreedBy *uuid.UUID) map[string]any {
	e := map[string]any{"method": "whatsapp", "agreed_at": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), "note": "The Owner agreed in a message."}
	if agreedBy != nil {
		e["agreed_by_user_id"] = *agreedBy
	}
	return e
}

// route is one revision route of the table in doc 03 §7.1.
type hxRoute struct {
	name, tail string
	admin      bool
	capability authz.Capability
	body       func(sha [32]byte) any
}

func hxRoutes() []hxRoute {
	return []hxRoute{
		{"withdraw", "/withdraw", false, authz.ContentDraftEdit, nil},
		{"withdraw", "/withdraw", true, authz.RestaurantsDraftEdit, nil},
	}
}

func (r hxRoute) path(rid, rev uuid.UUID) string {
	if r.admin {
		return hxAdmin(rid, "/revisions/"+rev.String()+r.tail)
	}
	return hxApp(rid, "/revisions/"+rev.String()+r.tail)
}

// TestRevisionRoutesPermissionMatrix: every route of the table, as every role
// of the group it is in. A role without the capability gets 403
// forbidden_capability (404 for a role that reaches no restaurant at all), one
// that holds it gets past the middleware (here: 404 for a revision that does
// not exist). The "—" cells of the table are routes that do not exist.
func TestRevisionRoutesPermissionMatrix(t *testing.T) {
	x := newHx(t)
	clients := map[string]*hxClient{
		"owner": x.restaurantClient(x.owner), "manager": x.restaurantClient(x.manager), "staff": x.restaurantClient(x.other),
		"platform_owner": x.adminClient(x.platformOwner), "menuly_admin": x.adminClient(x.admin),
		"photographer": x.adminClient(x.photographer), "support": x.adminClient(x.support),
	}
	missing := uuid.New()
	var zero [32]byte
	checked := 0
	for _, route := range hxRoutes() {
		for _, role := range authz.SystemRoles {
			if (role.Scope == authz.ScopeInternal) != route.admin {
				continue
			}
			var body any
			if route.body != nil {
				body = route.body(zero)
			}
			rec := x.send(clients[role.Key], http.MethodPost, route.path(x.a, missing), body)
			name := fmt.Sprintf("%s %s as %s", map[bool]string{false: "app", true: "admin"}[route.admin], route.name, role.Key)
			checked++
			holds := slices.Contains(role.Capabilities, route.capability)
			reaches := !route.admin || slices.Contains(role.Capabilities, authz.RestaurantsAccessAll)
			switch {
			case !reaches:
				hxExpect(t, name, rec, http.StatusNotFound, "not_found")
			case !holds:
				hxExpect(t, name, rec, http.StatusForbidden, "forbidden_capability")
			default:
				hxExpect(t, name, rec, http.StatusNotFound, "not_found") // past the middleware: the revision does not exist
			}
		}
	}
	if checked != 3+4 {
		t.Errorf("checked %d role and route pairs", checked)
	}
	// The holders in the table, spelled out: the same answer from the sets of authz.SystemRoles.
	for _, r := range hxRoutes() {
		holders := []string{"owner", "manager"}
		if r.admin {
			holders = []string{"platform_owner", "menuly_admin"}
		}
		for _, role := range authz.SystemRoles {
			if (role.Scope == authz.ScopeInternal) == r.admin && slices.Contains(role.Capabilities, r.capability) != slices.Contains(holders, role.Key) {
				t.Errorf("admin %t: %s holds %s: %t, the table says %v", r.admin, role.Key, r.capability, !slices.Contains(holders, role.Key), holders)
			}
		}
	}
	// A revision is no longer submitted, approved or sent on its own (D-116,
	// D-143): a Save and the review requests do that.
	for _, tail := range []string{"/submit", "/approve", "/request-changes", "/approve-on-behalf", "/external-approvals", "/internal-review", "/return", "/send"} {
		for _, at := range []struct {
			cl   *hxClient
			path string
		}{
			{clients["owner"], hxApp(x.a, "/revisions/"+missing.String()+tail)},
			{clients["platform_owner"], hxAdmin(x.a, "/revisions/"+missing.String()+tail)},
		} {
			hxExpect(t, "removed route "+at.path, x.sendWith(at.cl, http.MethodPost, at.path, map[string]any{}, false), http.StatusNotFound, "not_found")
		}
	}
}

// TestForeignRevisionIsNotFound: a revision of restaurant B asked through restaurant A's
// path is not found, whoever asks, and nothing of B changes. B's own Manager
// withdraws it (positive control).
func TestForeignRevisionIsNotFound(t *testing.T) {
	x := newHx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	_, rev := x.revisionOf(x.b, x.foreign, false, plain, content.StateDraft)
	for _, route := range hxRoutes() {
		cl := owner
		if route.admin {
			cl = po
		}
		hxExpect(t, fmt.Sprintf("admin %t through A", route.admin), x.send(cl, http.MethodPost, route.path(x.a, rev.ID), nil), http.StatusNotFound, "not_found")
		if got := x.state(rev.ID); got != content.StateDraft {
			t.Errorf("through A moved B's revision to %s", got)
		}
	}
	hxExpect(t, "withdraw in B", x.send(x.restaurantClient(x.foreign), http.MethodPost, hxApp(x.b, "/revisions/"+rev.ID.String()+"/withdraw"), nil), http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateDiscarded {
		t.Errorf("B's own withdraw left the revision %s", x.state(rev.ID))
	}
}

// TestReadOnlyRestaurantRefusesApproval: while the restaurant's dashboard access
// is read-only, the restaurant's withdraw answers 403 restaurant_read_only and
// nothing changes.
func TestReadOnlyRestaurantRefusesApproval(t *testing.T) {
	x := newHx(t)
	x.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, x.a)
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "withdraw", x.send(x.restaurantClient(x.owner), http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/withdraw"), nil),
		http.StatusForbidden, "restaurant_read_only")
	if got := x.state(rev.ID); got != content.StateDraft {
		t.Errorf("revision is %s", got)
	}
}
