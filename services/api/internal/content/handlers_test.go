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
	"strings"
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
	sha := func(s [32]byte) any { return map[string]any{"content_sha256": hex(s)} }
	return []hxRoute{
		{"submit", "/submit", false, authz.ContentDraftEdit, func([32]byte) any { return map[string]any{"version": 1} }},
		{"withdraw", "/withdraw", false, authz.ContentDraftEdit, nil},
		{"approve", "/approve", false, authz.ContentApprove, sha},
		{"request-changes", "/request-changes", false, authz.ContentApprove, func(s [32]byte) any {
			return map[string]any{"content_sha256": hex(s), "comment": "Please add the portion."}
		}},
		{"submit", "/submit", true, authz.RestaurantsDraftEdit, func([32]byte) any { return map[string]any{"version": 1} }},
		{"internal-review", "/internal-review", true, authz.RestaurantsDraftEdit, func([32]byte) any { return map[string]any{"version": 1} }},
		{"return", "/return", true, authz.ContentReview, func([32]byte) any { return map[string]any{} }},
		{"send", "/send", true, authz.ContentReview, nil},
		{"withdraw", "/withdraw", true, authz.RestaurantsDraftEdit, nil},
		{"approve-on-behalf", "/approve-on-behalf", true, authz.RestaurantsContentApprove, func(s [32]byte) any {
			return map[string]any{"content_sha256": hex(s), "evidence": hxEvidence(nil)}
		}},
		{"request-changes", "/request-changes", true, authz.RestaurantsContentApprove, func(s [32]byte) any {
			return map[string]any{"content_sha256": hex(s), "comment": "Please add the portion.", "evidence": hxEvidence(nil)}
		}},
		{"external-approvals", "/external-approvals", true, authz.ContentExternalApprovalRecord, func(s [32]byte) any {
			return map[string]any{"content_sha256": hex(s), "approver_user_id": uuid.New(), "evidence": hxEvidence(nil)}
		}},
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
	if checked != 4*3+8*4 {
		t.Errorf("checked %d role and route pairs", checked)
	}
	// The holders in the table, spelled out: the same answer from the sets of authz.SystemRoles.
	for route, holders := range map[string][]string{
		"app submit": {"owner", "manager"}, "app withdraw": {"owner", "manager"}, "app approve": {"owner", "manager"}, "app request-changes": {"owner", "manager"},
		"admin submit": {"platform_owner", "menuly_admin"}, "admin internal-review": {"platform_owner", "menuly_admin"},
		"admin return": {"platform_owner", "menuly_admin"}, "admin send": {"platform_owner", "menuly_admin"}, "admin withdraw": {"platform_owner", "menuly_admin"},
		"admin approve-on-behalf": {"platform_owner", "menuly_admin"}, "admin request-changes": {"platform_owner", "menuly_admin"},
		"admin external-approvals": {"platform_owner", "menuly_admin"},
	} {
		parts := strings.SplitN(route, " ", 2)
		for _, r := range hxRoutes() {
			if r.admin != (parts[0] == "admin") || r.name != parts[1] {
				continue
			}
			for _, role := range authz.SystemRoles {
				if (role.Scope == authz.ScopeInternal) == r.admin && slices.Contains(role.Capabilities, r.capability) != slices.Contains(holders, role.Key) {
					t.Errorf("%s: %s holds %s: %t, the table says %v", route, role.Key, r.capability, !slices.Contains(holders, role.Key), holders)
				}
			}
		}
	}
	// Routes that exist in one group only: the other group does not serve them.
	for tail, group := range map[string]bool{"/approve": true, "/approve-on-behalf": false, "/external-approvals": false, "/internal-review": false, "/return": false, "/send": false} {
		cl, path := clients["platform_owner"], hxApp(x.a, "/revisions/"+missing.String()+tail)
		if !group { // an admin-only route asked on the app host, by an Owner
			cl = clients["owner"]
		} else { // an app-only route asked on the admin host, by the Platform Owner
			path = hxAdmin(x.a, "/revisions/"+missing.String()+tail)
		}
		hxExpect(t, "route that does not exist: "+tail, x.sendWith(cl, http.MethodPost, path, map[string]any{}, false), http.StatusNotFound, "not_found")
	}
}

// TestForeignRevisionIsNotFound: a revision of restaurant B asked through restaurant A's
// path is not found, whoever asks and on every route, and nothing of B changes. The
// positive control covers two routes: B's own Manager withdraws a B revision, and the
// Platform Owner, who reaches both restaurants, approves one on B's path.
func TestForeignRevisionIsNotFound(t *testing.T) {
	x := newHx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	bUser := x.restaurantClient(x.foreign) // a Manager of B
	// The state each route needs its revision in.
	needs := map[string]string{"submit": content.StateDraft, "internal-review": content.StateDraft, "return": content.StateInternalReview,
		"send": content.StateInternalReview, "withdraw": content.StateDraft}
	for _, route := range hxRoutes() {
		state, ok := needs[route.name]
		if !ok {
			state = content.StateAwaitingApproval
		}
		_, rev := x.revisionOf(x.b, x.foreign, false, plain, state)
		cl := owner
		if route.admin {
			cl = po
		}
		var body any
		if route.body != nil {
			body = route.body(rev.SHA256)
		}
		before := x.state(rev.ID)
		name := fmt.Sprintf("%s %s", map[bool]string{false: "app", true: "admin"}[route.admin], route.name)
		hxExpect(t, name+" through A", x.send(cl, http.MethodPost, route.path(x.a, rev.ID), body), http.StatusNotFound, "not_found")
		if got := x.state(rev.ID); got != before {
			t.Errorf("%s through A moved B's revision from %s to %s", name, before, got)
		}
	}
	// Positive control: the same routes, B's path, B's own approver and the Platform Owner, who reaches both.
	_, rev := x.revisionOf(x.b, x.foreign, false, plain, content.StateDraft)
	hxExpect(t, "withdraw in B", x.send(bUser, http.MethodPost, hxApp(x.b, "/revisions/"+rev.ID.String()+"/withdraw"), nil), http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateDiscarded {
		t.Errorf("B's own withdraw left the revision %s", x.state(rev.ID))
	}
	_, rev = x.revisionOf(x.b, x.foreign, false, plain, content.StateAwaitingApproval)
	hxExpect(t, "approve in B", x.send(po, http.MethodPost, hxAdmin(x.b, "/revisions/"+rev.ID.String()+"/approve-on-behalf"),
		map[string]any{"content_sha256": hex(rev.SHA256), "evidence": hxEvidence(&x.foreign)}), http.StatusOK, "")
}

// TestReadOnlyRestaurantRefusesApproval: while the restaurant's dashboard access
// is read-only, every unsafe revision route of the restaurant dashboard answers
// 403 restaurant_read_only and nothing changes (the team's routes are not the
// restaurant's access).
func TestReadOnlyRestaurantRefusesApproval(t *testing.T) {
	x := newHx(t)
	x.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, x.a)
	owner := x.restaurantClient(x.owner)
	for _, route := range hxRoutes() {
		if route.admin {
			continue
		}
		_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
		var body any
		if route.body != nil {
			body = route.body(rev.SHA256)
		}
		hxExpect(t, route.name, x.send(owner, http.MethodPost, route.path(x.a, rev.ID), body), http.StatusForbidden, "restaurant_read_only")
		if got := x.state(rev.ID); got != content.StateAwaitingApproval {
			t.Errorf("%s: revision is %s", route.name, got)
		}
	}
	if x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Error("an approval was written while the restaurant is read-only")
	}
}

// TestContentHashFormat: content_sha256 is 64 lowercase hexadecimal characters on
// every decision route: anything else is 400 and writes nothing; a well-formed
// hash that is not the revision's current one is 409 content_changed.
func TestContentHashFormat(t *testing.T) {
	x := newHx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	good := hex(rev.SHA256)
	for _, route := range hxRoutes() {
		switch route.name {
		case "approve", "request-changes", "approve-on-behalf", "external-approvals":
		default:
			continue
		}
		cl := owner
		if route.admin {
			cl = po
		}
		for name, bad := range map[string]any{
			"uppercase": strings.ToUpper(good), "63 characters": good[:63], "65 characters": good + "0", "not hex": strings.Repeat("g", 64),
			"empty": "", "with space": good[:63] + " ", "a number": 7, "null": nil,
		} {
			body := route.body(rev.SHA256).(map[string]any)
			body["content_sha256"] = bad
			hxExpect(t, fmt.Sprintf("%s %s: %s", map[bool]string{false: "app", true: "admin"}[route.admin], route.name, name),
				x.send(cl, http.MethodPost, route.path(x.a, rev.ID), body), http.StatusBadRequest, "invalid_request")
		}
		body := route.body(rev.SHA256).(map[string]any)
		delete(body, "content_sha256")
		hxExpect(t, route.name+": missing", x.send(cl, http.MethodPost, route.path(x.a, rev.ID), body), http.StatusBadRequest, "invalid_request")
		body["content_sha256"] = strings.Repeat("0", 64)
		hxExpect(t, route.name+": another hash", x.send(cl, http.MethodPost, route.path(x.a, rev.ID), body), http.StatusConflict, "content_changed")
	}
	if got := x.state(rev.ID); got != content.StateAwaitingApproval || x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Errorf("refused requests changed the revision to %s or wrote approvals", got)
	}
	hxExpect(t, "the right hash", x.send(owner, http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/approve"), map[string]any{"content_sha256": good}),
		http.StatusOK, "")
}

// TestApproveInApp: the Owner approves a Manager's submitted revision; the approval
// records the revision's hash and the channel; approving again is 409; a Manager
// who is the editor may approve too (D-41: no editor rule for the restaurant).
func TestApproveInApp(t *testing.T) {
	x := newHx(t)
	owner, manager := x.restaurantClient(x.owner), x.restaurantClient(x.manager)
	item, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "submit", x.send(manager, http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/submit"), map[string]any{"version": rev.Version}),
		http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateAwaitingApproval {
		t.Fatalf("state after submit %s", x.state(rev.ID))
	}
	// A stale version is a conflict and logged as edit.conflict_detected.
	_, other := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "stale submit", x.send(manager, http.MethodPost, hxApp(x.a, "/revisions/"+other.ID.String()+"/submit"), map[string]any{"version": 7}),
		http.StatusConflict, "version_conflict")
	if !strings.Contains(x.logs.String(), `"expected_version":7`) || !strings.Contains(x.logs.String(), "edit.conflict_detected") {
		t.Errorf("no edit.conflict_detected in the log: %s", x.logs.String())
	}

	rec := x.send(owner, http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/approve"), map[string]any{"content_sha256": hex(rev.SHA256)})
	hxExpect(t, "approve", rec, http.StatusOK, "")
	var got struct {
		ID string `json:"approval_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	a := x.approvals(rev.ID)
	if len(a) != 1 || got.ID == "" || a[0].Capacity != content.CapacityRestaurantApprover || a[0].Channel != content.ChannelReview || a[0].Approver != x.owner ||
		hex([32]byte(a[0].Hash)) != hex(rev.SHA256) {
		t.Errorf("approvals %+v answer %s", a, rec.Body.String())
	}
	if p := x.pointer(item); p == nil || *p != rev.ID || x.state(rev.ID) != content.StateApproved {
		t.Errorf("item pointer %v state %s", p, x.state(rev.ID))
	}
	hxExpect(t, "approve twice", x.send(owner, http.MethodPost, hxApp(x.a, "/revisions/"+rev.ID.String()+"/approve"), map[string]any{"content_sha256": hex(rev.SHA256)}),
		http.StatusConflict, "revision_state")

	// Evidence from an approver in the app is refused.
	_, ev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	rec = x.send(owner, http.MethodPost, hxApp(x.a, "/revisions/"+ev.ID.String()+"/approve"),
		map[string]any{"content_sha256": hex(ev.SHA256), "evidence": hxEvidence(&x.owner)})
	hxExpect(t, "evidence from an approver", rec, http.StatusUnprocessableEntity, "validation")
	if hxFieldErrors(t, rec)["evidence"] != "evidence_not_allowed" {
		t.Errorf("errors %v", hxFieldErrors(t, rec))
	}
}

// TestApproveJainVeganNeedsDietaryCapability (D-16): approving content that sets Jain-friendly
// or Vegan needs content.dietary_attributes.set on top of content.approve.
func TestApproveJainVeganNeedsDietaryCapability(t *testing.T) {
	x := newHx(t)
	jain := content.ItemContent{NameEN: "Plain Dosa", DietaryClass: "veg", JainFriendly: true, AllergenState: "none_confirmed"}
	_, rev := x.revisionOf(x.a, x.manager, false, jain, content.StateAwaitingApproval)
	// A restaurant user whose role holds content.approve and not the dietary capability.
	role, approver := uuid.New(), x.user("restaurant")
	x.exec(`UPDATE users SET status = 'active' WHERE id = $1`, approver)
	x.exec(`INSERT INTO roles (id, key, scope, is_system, name) VALUES ($1, 'test_approver', 'restaurant', false, 'Test approver')`, role)
	for _, c := range []string{"content.approve", "dashboard.view"} {
		x.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, $2)`, role, c)
	}
	x.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, false, 'active')`,
		uuid.New(), x.a, approver, role)
	path := hxApp(x.a, "/revisions/"+rev.ID.String()+"/approve")
	body := map[string]any{"content_sha256": hex(rev.SHA256)}
	hxExpect(t, "without the dietary capability", x.send(x.restaurantClient(approver), http.MethodPost, path, body), http.StatusForbidden, "forbidden_capability")
	if x.state(rev.ID) != content.StateAwaitingApproval {
		t.Errorf("a refused approval left %s", x.state(rev.ID))
	}
	hxExpect(t, "Owner", x.send(x.restaurantClient(x.owner), http.MethodPost, path, body), http.StatusOK, "")
}

// TestRequestChangesRoutes: the Owner requests changes with a comment; the revision
// goes to changes_requested with the comment; a missing or empty comment is 422
// comment_required; the team does it on the restaurant's behalf with evidence.
func TestRequestChangesRoutes(t *testing.T) {
	x := newHx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	path := hxApp(x.a, "/revisions/"+rev.ID.String()+"/request-changes")
	for name, body := range map[string]any{
		"no comment":   map[string]any{"content_sha256": hex(rev.SHA256)},
		"empty":        map[string]any{"content_sha256": hex(rev.SHA256), "comment": "   "},
		"control char": map[string]any{"content_sha256": hex(rev.SHA256), "comment": "a\x00b"},
		"too long":     map[string]any{"content_sha256": hex(rev.SHA256), "comment": strings.Repeat("x", 1001)},
	} {
		rec := x.send(owner, http.MethodPost, path, body)
		hxExpect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if c := hxFieldErrors(t, rec)["comment"]; c != "comment_required" && c != "comment_invalid" {
			t.Errorf("%s: errors %v", name, hxFieldErrors(t, rec))
		}
	}
	rec := x.send(owner, http.MethodPost, path, map[string]any{"content_sha256": hex(rev.SHA256), "comment": "Please add the portion size.", "evidence": hxEvidence(&x.owner)})
	hxExpect(t, "evidence from a decider in the app", rec, http.StatusUnprocessableEntity, "validation")
	if hxFieldErrors(t, rec)["evidence"] != "evidence_not_allowed" {
		t.Errorf("errors %v", hxFieldErrors(t, rec))
	}
	hxExpect(t, "request changes", x.send(owner, http.MethodPost, path, map[string]any{"content_sha256": hex(rev.SHA256), "comment": "  Please add the portion size. "}),
		http.StatusNoContent, "")
	var state, comment string
	if err := x.d.Admin.QueryRow(context.Background(), `SELECT state, review_comment FROM menu_item_revisions WHERE id = $1`, rev.ID).Scan(&state, &comment); err != nil {
		t.Fatal(err)
	}
	if state != content.StateChangesRequested || comment != "Please add the portion size." {
		t.Errorf("state %s comment %q", state, comment)
	}
	// On the restaurant's behalf: evidence required; an editor never decides.
	_, rev2 := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	adminPath := hxAdmin(x.a, "/revisions/"+rev2.ID.String()+"/request-changes")
	rec = x.send(po, http.MethodPost, adminPath, map[string]any{"content_sha256": hex(rev2.SHA256), "comment": "The Owner asked for a change."})
	hxExpect(t, "on behalf without evidence", rec, http.StatusUnprocessableEntity, "validation")
	if hxFieldErrors(t, rec)["evidence"] != "evidence_required" {
		t.Errorf("errors %v", hxFieldErrors(t, rec))
	}
	hxExpect(t, "on behalf", x.send(po, http.MethodPost, adminPath,
		map[string]any{"content_sha256": hex(rev2.SHA256), "comment": "The Owner asked for a change.", "evidence": hxEvidence(&x.owner)}), http.StatusNoContent, "")
	if x.state(rev2.ID) != content.StateChangesRequested {
		t.Errorf("state %s", x.state(rev2.ID))
	}
	// A Menuly Admin who edited the revision cannot decide for the restaurant.
	_, rev3 := x.revisionOf(x.a, x.admin, true, plain, content.StateAwaitingApproval)
	hxExpect(t, "editor on behalf", x.send(x.adminClient(x.admin), http.MethodPost, hxAdmin(x.a, "/revisions/"+rev3.ID.String()+"/request-changes"),
		map[string]any{"content_sha256": hex(rev3.SHA256), "comment": "x", "evidence": hxEvidence(&x.owner)}), http.StatusConflict, "own_edit")
}

// TestApproveOnBehalfRoute: the team approves on the restaurant's behalf with
// evidence; every evidence rule answers with its field code; the editor of the
// revision never approves; dietary data is allowed here.
func TestApproveOnBehalfRoute(t *testing.T) {
	x := newHx(t)
	po := x.adminClient(x.platformOwner)
	dietary := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: "none_confirmed"}
	item, rev := x.revisionOf(x.a, x.manager, false, dietary, content.StateAwaitingApproval)
	path := hxAdmin(x.a, "/revisions/"+rev.ID.String()+"/approve-on-behalf")
	sha := hex(rev.SHA256)
	refuse := func(name string, evidence any, field, code string) {
		t.Helper()
		body := map[string]any{"content_sha256": sha}
		if evidence != nil {
			body["evidence"] = evidence
		}
		rec := x.send(po, http.MethodPost, path, body)
		hxExpect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if got := hxFieldErrors(t, rec)[field]; got != code {
			t.Errorf("%s: errors %v, want %s %s", name, hxFieldErrors(t, rec), field, code)
		}
	}
	refuse("no evidence", nil, "evidence", "evidence_required")
	e := hxEvidence(&x.owner)
	e["method"] = "carrier pigeon"
	refuse("bad method", e, "evidence.method", "method_invalid")
	e = hxEvidence(&x.owner)
	e["note"] = "   "
	refuse("empty note", e, "evidence.note", "note_invalid")
	e = hxEvidence(&x.owner)
	e["agreed_at"] = time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	refuse("agreed in the future", e, "evidence.agreed_at", "agreed_at_invalid")
	e = hxEvidence(&x.owner)
	e["agreed_at"] = time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339) // before the submission, two hours ago
	refuse("agreed before the submission", e, "evidence.agreed_at", "agreed_at_invalid")
	refuse("agreed by Staff", hxEvidence(&x.other), "evidence.agreed_by_user_id", "agreed_by_invalid")
	refuse("agreed by nobody", hxEvidence(nil), "evidence.agreed_by_user_id", "agreed_by_invalid")
	if x.state(rev.ID) != content.StateAwaitingApproval || x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Fatalf("refused requests wrote something: %s", x.state(rev.ID))
	}
	rec := x.send(po, http.MethodPost, path, map[string]any{"content_sha256": sha, "evidence": hxEvidence(&x.manager)})
	hxExpect(t, "approve on behalf", rec, http.StatusOK, "")
	a := x.approvals(rev.ID)
	if len(a) != 1 || a[0].Capacity != content.CapacityOnBehalf || a[0].Channel != content.ChannelOnBehalf || a[0].Approver != x.platformOwner ||
		a[0].AgreedBy == nil || *a[0].AgreedBy != x.manager || a[0].Method == nil || *a[0].Method != "whatsapp" {
		t.Errorf("approvals %+v", a)
	}
	if p := x.pointer(item); p == nil || *p != rev.ID {
		t.Errorf("pointer %v", p)
	}
	// The Menuly Admin who edited a revision does not approve it for the restaurant.
	_, mine := x.revisionOf(x.a, x.admin, true, plain, content.StateAwaitingApproval)
	hxExpect(t, "editor approves on behalf", x.send(x.adminClient(x.admin), http.MethodPost, hxAdmin(x.a, "/revisions/"+mine.ID.String()+"/approve-on-behalf"),
		map[string]any{"content_sha256": hex(mine.SHA256), "evidence": hxEvidence(&x.owner)}), http.StatusConflict, "own_edit")
	// Jain-friendly needs restaurants.dietary_attributes.set: remove it from the Menuly Admin's role.
	jain := content.ItemContent{NameEN: "Plain Dosa", DietaryClass: "veg", JainFriendly: true, AllergenState: "none_confirmed"}
	_, jr := x.revisionOf(x.a, x.manager, false, jain, content.StateAwaitingApproval)
	x.exec(`DELETE FROM role_capabilities WHERE role_id = $1 AND capability = 'restaurants.dietary_attributes.set'`, x.roles["menuly_admin"])
	hxExpect(t, "jain without the capability", x.send(x.adminClient(x.admin), http.MethodPost, hxAdmin(x.a, "/revisions/"+jr.ID.String()+"/approve-on-behalf"),
		map[string]any{"content_sha256": hex(jr.SHA256), "evidence": hxEvidence(&x.owner)}), http.StatusForbidden, "forbidden_capability")
}

// TestExternalApprovalRoute: the team records an approval given outside the app. The
// approver is who agreed, so a request that also names agreed_by_user_id is 400
// and writes nothing; the recorder is never the approver or an editor; dietary
// changes are refused.
func TestExternalApprovalRoute(t *testing.T) {
	x := newHx(t)
	recorder := x.adminClient(x.admin)
	item, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	path := hxAdmin(x.a, "/revisions/"+rev.ID.String()+"/external-approvals")
	sha := hex(rev.SHA256)
	body := func(approver uuid.UUID, ev map[string]any) map[string]any {
		return map[string]any{"content_sha256": sha, "approver_user_id": approver, "evidence": ev}
	}
	// 400: the evidence names who agreed; no approver; no body shape.
	hxExpect(t, "agreed_by sent", x.send(recorder, http.MethodPost, path, body(x.owner, hxEvidence(&x.owner))), http.StatusBadRequest, "invalid_request")
	hxExpect(t, "agreed_by sent, another user", x.send(recorder, http.MethodPost, path, body(x.owner, hxEvidence(&x.manager))), http.StatusBadRequest, "invalid_request")
	hxExpect(t, "no approver", x.send(recorder, http.MethodPost, path, map[string]any{"content_sha256": sha, "evidence": hxEvidence(nil)}), http.StatusBadRequest, "invalid_request")
	if x.n(`SELECT count(*) FROM approvals`) != 0 || x.state(rev.ID) != content.StateAwaitingApproval {
		t.Fatal("a refused request wrote something")
	}
	refuse := func(name string, b map[string]any, status int, field, code string) {
		t.Helper()
		rec := x.send(recorder, http.MethodPost, path, b)
		hxExpect(t, name, rec, status, "")
		if field != "" && hxFieldErrors(t, rec)[field] != code {
			t.Errorf("%s: errors %v, want %s %s", name, hxFieldErrors(t, rec), field, code)
		}
	}
	refuse("approver is Staff", body(x.other, hxEvidence(nil)), http.StatusUnprocessableEntity, "approver_user_id", "approver_invalid")
	refuse("approver is a removed Manager", body(x.removed, hxEvidence(nil)), http.StatusUnprocessableEntity, "approver_user_id", "approver_invalid")
	refuse("approver is the recorder", body(x.admin, hxEvidence(nil)), http.StatusUnprocessableEntity, "approver_user_id", "approver_invalid")
	refuse("no evidence", map[string]any{"content_sha256": sha, "approver_user_id": x.owner}, http.StatusUnprocessableEntity, "evidence", "evidence_required")
	bad := hxEvidence(nil)
	bad["agreed_at"] = time.Now().Add(-3 * time.Hour).UTC().Format(time.RFC3339)
	refuse("agreed before the submission", body(x.owner, bad), http.StatusUnprocessableEntity, "evidence.agreed_at", "agreed_at_invalid")
	rec := x.send(recorder, http.MethodPost, path, body(x.owner, hxEvidence(nil)))
	hxExpect(t, "record", rec, http.StatusOK, "")
	a := x.approvals(rev.ID)
	if len(a) != 1 || a[0].Capacity != content.CapacityRestaurantApprover || a[0].Channel != content.ChannelExternal || a[0].Approver != x.owner ||
		a[0].RecordedBy == nil || *a[0].RecordedBy != x.admin || a[0].AgreedBy == nil || *a[0].AgreedBy != x.owner {
		t.Errorf("approvals %+v", a)
	}
	if p := x.pointer(item); p == nil || *p != rev.ID {
		t.Errorf("pointer %v", p)
	}
	// A dietary change cannot be approved this way.
	dietary := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: "contains", AllergenCodes: []string{"milk"}}
	_, dr := x.revisionOf(x.a, x.manager, false, dietary, content.StateAwaitingApproval)
	rec = x.send(recorder, http.MethodPost, hxAdmin(x.a, "/revisions/"+dr.ID.String()+"/external-approvals"),
		map[string]any{"content_sha256": hex(dr.SHA256), "approver_user_id": x.owner, "evidence": hxEvidence(nil)})
	hxExpect(t, "dietary", rec, http.StatusUnprocessableEntity, "validation")
	if hxFieldErrors(t, rec)["evidence"] != "external_not_allowed_dietary" {
		t.Errorf("errors %v", hxFieldErrors(t, rec))
	}
	// A recorder who edited the revision never records its approval.
	_, mine := x.revisionOf(x.a, x.admin, true, plain, content.StateAwaitingApproval)
	hxExpect(t, "recorder is an editor", x.send(recorder, http.MethodPost, hxAdmin(x.a, "/revisions/"+mine.ID.String()+"/external-approvals"),
		map[string]any{"content_sha256": hex(mine.SHA256), "approver_user_id": x.owner, "evidence": hxEvidence(nil)}), http.StatusConflict, "own_edit")
}

// TestTeamDraftActionsRoutes: internal review, return with a comment, send, withdraw
// by the team, through the admin routes, and what the restaurant's withdraw
// refuses.
func TestTeamDraftActionsRoutes(t *testing.T) {
	x := newHx(t)
	admin, manager := x.adminClient(x.admin), x.restaurantClient(x.manager)
	post := func(c *hxClient, rev uuid.UUID, group bool, tail string, body any) *httptest.ResponseRecorder {
		path := hxApp(x.a, "/revisions/"+rev.String()+tail)
		if group {
			path = hxAdmin(x.a, "/revisions/"+rev.String()+tail)
		}
		return x.send(c, http.MethodPost, path, body)
	}
	_, rev := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "internal-review", post(admin, rev.ID, true, "/internal-review", map[string]any{"version": rev.Version}), http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateInternalReview {
		t.Fatalf("state %s", x.state(rev.ID))
	}
	rec := post(admin, rev.ID, true, "/return", map[string]any{"comment": strings.Repeat("x", 1001)})
	hxExpect(t, "return with a long comment", rec, http.StatusUnprocessableEntity, "validation")
	if hxFieldErrors(t, rec)["comment"] != "comment_invalid" {
		t.Errorf("errors %v", hxFieldErrors(t, rec))
	}
	hxExpect(t, "return", post(admin, rev.ID, true, "/return", map[string]any{"comment": "Check the spelling."}), http.StatusNoContent, "")
	var comment string
	if err := x.d.Admin.QueryRow(context.Background(), `SELECT state || ':' || review_comment FROM menu_item_revisions WHERE id = $1`, rev.ID).Scan(&comment); err != nil {
		t.Fatal(err)
	}
	if comment != "draft:Check the spelling." {
		t.Errorf("after return: %q", comment)
	}
	hxExpect(t, "return a draft", post(admin, rev.ID, true, "/return", map[string]any{}), http.StatusConflict, "revision_state")
	hxExpect(t, "send a draft", post(admin, rev.ID, true, "/send", nil), http.StatusConflict, "revision_state")
	// Internal review again, then send: awaiting approval with a submission time.
	d := x.currentVersion(rev.ID)
	hxExpect(t, "internal-review again", post(admin, rev.ID, true, "/internal-review", map[string]any{"version": d}), http.StatusNoContent, "")
	hxExpect(t, "send", post(admin, rev.ID, true, "/send", nil), http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateAwaitingApproval || x.n(`SELECT count(*) FROM menu_item_revisions WHERE id = $1 AND submitted_at IS NOT NULL AND review_comment IS NULL`, rev.ID) != 1 {
		t.Errorf("after send: %s", x.state(rev.ID))
	}
	// The restaurant withdraws drafts, not what awaits approval; the team withdraws both.
	hxExpect(t, "restaurant withdraws an awaiting revision", post(manager, rev.ID, false, "/withdraw", nil), http.StatusConflict, "revision_state")
	hxExpect(t, "team withdraws it", post(admin, rev.ID, true, "/withdraw", nil), http.StatusNoContent, "")
	if x.state(rev.ID) != content.StateDiscarded {
		t.Errorf("after withdraw: %s", x.state(rev.ID))
	}
	_, draft := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "restaurant withdraws a draft", post(manager, draft.ID, false, "/withdraw", nil), http.StatusNoContent, "")
	// The restaurant's submit and the team's submit both reach awaiting approval.
	_, d2 := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "team submit", post(admin, d2.ID, true, "/submit", map[string]any{"version": d2.Version}), http.StatusNoContent, "")
	if x.state(d2.ID) != content.StateAwaitingApproval {
		t.Errorf("after team submit: %s", x.state(d2.ID))
	}
	// The comment of a return is optional: a request with no body at all returns the revision.
	_, nb := x.revisionOf(x.a, x.manager, false, plain, content.StateInternalReview)
	hxExpect(t, "return without a body", post(admin, nb.ID, true, "/return", nil), http.StatusNoContent, "")
	if x.state(nb.ID) != content.StateDraft {
		t.Errorf("after return without a body: %s", x.state(nb.ID))
	}
	// Bad bodies.
	_, d3 := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	hxExpect(t, "submit without a version", post(manager, d3.ID, false, "/submit", map[string]any{}), http.StatusBadRequest, "invalid_request")
	hxExpect(t, "submit with an unknown field", post(manager, d3.ID, false, "/submit", map[string]any{"version": 1, "state": "approved"}), http.StatusBadRequest, "invalid_request")
}

// currentVersion is the version of a revision, read as the superuser.
func (x *hx) currentVersion(rev uuid.UUID) int32 {
	x.t.Helper()
	var v int32
	if err := x.d.Admin.QueryRow(context.Background(), `SELECT version FROM menu_item_revisions WHERE id = $1`, rev).Scan(&v); err != nil {
		x.t.Fatal(err)
	}
	return v
}
