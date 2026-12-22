package content_test

// HTTP tests of the review request endpoints (T8 Task 5): the permission matrix
// of both route groups, restaurant isolation, what the restaurant sees, the
// first view, the team's queue and the happy path of each route. They run the
// real route table against MENULY_TEST_DATABASE_URL and are skipped without it;
// every response is checked against openapi.yaml.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
)

// noteRecorder is the Notifier of the tests: it records what Task 6 will email.
type noteRecorder struct {
	mu           sync.Mutex
	sent         []noteSent
	changes      []noteChanges
	translations []noteTranslations
}

type noteTranslations struct {
	Restaurant, Request uuid.UUID
	DecidedAt           time.Time
	Users               []uuid.UUID
}

func (n *noteRecorder) TranslationChanges(_ context.Context, _ pgx.Tx, rid, request uuid.UUID, decidedAt time.Time, users []uuid.UUID) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.translations = append(n.translations, noteTranslations{rid, request, decidedAt, users})
	return nil
}

type noteSent struct {
	Restaurant, Request uuid.UUID
	Users               []uuid.UUID
}

type noteChanges struct {
	Restaurant, Revision uuid.UUID
	Users                []uuid.UUID
}

func (n *noteRecorder) ReviewSent(_ context.Context, _ pgx.Tx, rid, id uuid.UUID, users []uuid.UUID) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.sent = append(n.sent, noteSent{rid, id, users})
	return nil
}

func (n *noteRecorder) ChangesRequested(_ context.Context, _ pgx.Tx, rid, rev uuid.UUID, users []uuid.UUID) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.changes = append(n.changes, noteChanges{rid, rev, users})
	return nil
}

// rhx is the HTTP fixture with the review helpers of rvFx.
type rhx struct {
	*hx
	f *rvFx
}

func newRhx(t *testing.T) *rhx {
	t.Helper()
	x := newHx(t)
	return &rhx{hx: x, f: &rvFx{apFx: x.apFx, support: x.support}}
}

// reviewOf makes a request of restaurant A with a target in each given state,
// sent when send is set, and returns it with the revisions.
func (x *rhx) sentRequest(title string, states ...string) (content.ReviewRequest, []content.Draft) {
	x.t.Helper()
	var ds []content.Draft
	var ids []uuid.UUID
	for _, s := range states {
		_, d := x.revisionOf(x.a, x.manager, false, plain, s) // submitted two hours ago, as the approvals of this file expect
		ds = append(ds, d)
		ids = append(ids, d.ID)
	}
	r := x.f.mustCreate(title, ids...)
	x.f.mustSend(r, time.Now().Add(-time.Hour))
	return x.reread(r.ID), ds
}

func (x *rhx) reread(id uuid.UUID) content.ReviewRequest {
	x.t.Helper()
	row := x.f.row(id)
	return content.ReviewRequest{ID: id, Version: row.Version, State: row.State}
}

func rrPath(rid uuid.UUID, admin bool, tail string) string {
	if admin {
		return hxAdmin(rid, "/review-requests"+tail)
	}
	return hxApp(rid, "/review-requests"+tail)
}

func body(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("response body %s: %v", rec.Body.String(), err)
	}
	return m
}

// rvRoute is one review route of the table in doc 03 §7.1.
type rvRoute struct {
	name, method string
	path         func(rid, id uuid.UUID) string
	admin        bool
	rule         string // restaurant, internal_restaurant or internal
	capability   authz.Capability
	body         any
	pass         int // the answer of a holder who asks for a request that does not exist
}

func rvRoutes() []rvRoute {
	ver := map[string]any{"version": 1}
	dec := map[string]any{"decisions": []any{map[string]any{"target_id": uuid.New(), "decision": "approved", "content_sha256": strings.Repeat("a", 64)}}}
	decAdmin := map[string]any{"decisions": dec["decisions"], "evidence": hxEvidence(nil)}
	app := func(tail string) func(rid, id uuid.UUID) string {
		return func(rid, id uuid.UUID) string {
			return rrPath(rid, false, strings.ReplaceAll(tail, "{id}", id.String()))
		}
	}
	adm := func(tail string) func(rid, id uuid.UUID) string {
		return func(rid, id uuid.UUID) string {
			return rrPath(rid, true, strings.ReplaceAll(tail, "{id}", id.String()))
		}
	}
	fixed := func(p string) func(rid, id uuid.UUID) string { return func(uuid.UUID, uuid.UUID) string { return p } }
	return []rvRoute{
		{"app list", http.MethodGet, app(""), false, "restaurant", authz.ContentApprove, nil, http.StatusOK},
		{"app detail", http.MethodGet, app("/{id}"), false, "restaurant", authz.ContentApprove, nil, http.StatusNotFound},
		{"app decisions", http.MethodPost, app("/{id}/decisions"), false, "restaurant", authz.ContentApprove, dec, http.StatusNotFound},
		{"admin list", http.MethodGet, adm(""), true, "internal_restaurant", authz.RestaurantsAccessAll, nil, http.StatusOK},
		{"admin detail", http.MethodGet, adm("/{id}"), true, "internal_restaurant", authz.RestaurantsAccessAll, nil, http.StatusNotFound},
		{"admin create", http.MethodPost, adm(""), true, "internal_restaurant", authz.ReviewRequestSend,
			map[string]any{"title": "Menu review", "revision_ids": []any{uuid.New()}}, http.StatusUnprocessableEntity},
		{"admin update", http.MethodPatch, adm("/{id}"), true, "internal_restaurant", authz.ReviewRequestSend, ver, http.StatusNotFound},
		{"admin send", http.MethodPost, adm("/{id}/send"), true, "internal_restaurant", authz.ReviewRequestSend, ver, http.StatusNotFound},
		{"admin cancel", http.MethodPost, adm("/{id}/cancel"), true, "internal_restaurant", authz.ReviewRequestSend, ver, http.StatusNotFound},
		{"admin decisions", http.MethodPost, adm("/{id}/decisions"), true, "internal_restaurant", authz.RestaurantsContentApprove, decAdmin, http.StatusNotFound},
		// A language Menuly approves refuses the send; an unknown request is not found.
		{"admin send translations", http.MethodPost, func(rid, _ uuid.UUID) string { return hxAdmin(rid, "/translations/kn/review-requests") }, true,
			"internal_restaurant", authz.ReviewRequestSend, map[string]any{"title": "Kannada", "translation_ids": []any{uuid.New()}}, http.StatusConflict},
		{"admin external translations", http.MethodPost, adm("/{id}/external-approvals"), true, "internal_restaurant", authz.ContentExternalApprovalRecord,
			map[string]any{"approver_user_id": uuid.New(), "evidence": hxEvidence(nil),
				"translations": []any{map[string]any{"target_id": uuid.New(), "content_sha256": strings.Repeat("a", 64)}}}, http.StatusNotFound},
		{"admin queue", http.MethodGet, fixed("/api/admin/review-requests"), true, "internal", authz.ContentReview, nil, http.StatusOK},
		{"admin assignees", http.MethodGet, fixed("/api/admin/review-assignees"), true, "internal", authz.ReviewRequestSend, nil, http.StatusOK},
	}
}

// TestReviewRoutesPermissionMatrix: every review route as every one of the seven
// roles. A role of the route's own group without the capability gets 403
// forbidden_capability (404 for an internal role that reaches no restaurant at
// all, as for every restaurant route: the Photographer); one that holds it gets
// past the middleware. A role of the other group asks a route its host does not
// serve: 404.
func TestReviewRoutesPermissionMatrix(t *testing.T) {
	x := newRhx(t)
	clients := map[string]*hxClient{
		"owner": x.restaurantClient(x.owner), "manager": x.restaurantClient(x.manager), "staff": x.restaurantClient(x.other),
		"platform_owner": x.adminClient(x.platformOwner), "menuly_admin": x.adminClient(x.admin),
		"photographer": x.adminClient(x.photographer), "support": x.adminClient(x.support),
	}
	missing := uuid.New()
	checked := 0
	for _, route := range rvRoutes() {
		for _, role := range authz.SystemRoles {
			name := fmt.Sprintf("%s as %s", route.name, role.Key)
			path := route.path(x.a, missing)
			sendAs := clients[role.Key]
			if (role.Scope == authz.ScopeInternal) != route.admin { // the other group's host does not serve it
				rec := x.sendWith(sendAs, route.method, path, route.body, false)
				hxExpect(t, name+" on the wrong host", rec, http.StatusNotFound, "")
				checked++
				continue
			}
			rec := x.send(sendAs, route.method, path, route.body)
			holds := slices.Contains(role.Capabilities, route.capability)
			reaches := route.rule != "internal_restaurant" || slices.Contains(role.Capabilities, authz.RestaurantsAccessAll)
			switch {
			case !reaches:
				hxExpect(t, name, rec, http.StatusNotFound, "not_found")
			case !holds:
				hxExpect(t, name, rec, http.StatusForbidden, "forbidden_capability")
			default:
				hxExpect(t, name, rec, route.pass, "")
			}
			checked++
		}
	}
	if want := len(rvRoutes()) * len(authz.SystemRoles); checked != want {
		t.Errorf("checked %d role and route pairs, want %d", checked, want)
	}
	// The holders in the table of doc 03 §7.1, spelled out.
	for name, holders := range map[string][]string{
		"app list": {"owner", "manager"}, "app detail": {"owner", "manager"}, "app decisions": {"owner", "manager"},
		"admin list": {"platform_owner", "menuly_admin", "support"}, "admin detail": {"platform_owner", "menuly_admin", "support"},
		"admin create": {"platform_owner", "menuly_admin"}, "admin update": {"platform_owner", "menuly_admin"}, "admin send": {"platform_owner", "menuly_admin"},
		"admin cancel": {"platform_owner", "menuly_admin"}, "admin decisions": {"platform_owner", "menuly_admin"},
		"admin send translations": {"platform_owner", "menuly_admin"}, "admin external translations": {"platform_owner", "menuly_admin"},
		"admin queue": {"platform_owner", "menuly_admin"}, "admin assignees": {"platform_owner", "menuly_admin"},
	} {
		for _, r := range rvRoutes() {
			if r.name != name {
				continue
			}
			for _, role := range authz.SystemRoles {
				if (role.Scope == authz.ScopeInternal) == r.admin && slices.Contains(role.Capabilities, r.capability) != slices.Contains(holders, role.Key) {
					t.Errorf("%s: %s holds %s: %t, the table says %v", name, role.Key, r.capability, !slices.Contains(holders, role.Key), holders)
				}
			}
		}
	}
}

// TestForeignReviewRequestIsNotFound: a request of restaurant B asked through
// restaurant A's path is not found on every route, whoever asks, and nothing of
// B changes. The positive control is B's own path.
func TestForeignReviewRequestIsNotFound(t *testing.T) {
	x := newRhx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	bUser := x.restaurantClient(x.foreign)
	_, revs := x.item(x.b, -1, "awaiting_approval")
	rid, target := uuid.New(), uuid.New()
	x.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, sent_at, target_count, pending_count) VALUES ($1, $2, 'In B', 'sent_to_owner', $3, now(), 1, 1)`, rid, x.b, x.admin)
	x.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256) VALUES ($1, $2, $3, 'item_revision', $4, $5)`, target, x.b, rid, revs[0], itemSHA[:])
	sha := hex(itemSHA)
	dec := map[string]any{"decisions": []any{map[string]any{"target_id": target, "decision": "approved", "content_sha256": sha}}}
	for _, route := range rvRoutes() {
		// The two translation routes name no existing request of B here; a request of B's
		// translations is covered by TestTranslationRequestIsolation.
		if route.rule == "internal" || strings.HasSuffix(route.name, "list") || route.name == "admin create" || strings.HasSuffix(route.name, "translations") {
			continue
		}
		cl, b := owner, route.body
		if route.admin {
			cl = po
		}
		if strings.HasSuffix(route.name, "decisions") {
			b = dec
			if route.admin {
				b = map[string]any{"decisions": dec["decisions"], "evidence": hxEvidence(&x.foreign)}
			}
		}
		hxExpect(t, route.name+" through A", x.send(cl, route.method, route.path(x.a, rid), b), http.StatusNotFound, "not_found")
	}
	if row := x.f.row(rid); row.State != "sent_to_owner" || row.Pending != 1 || row.FirstViewedAt != nil || row.Version != 1 || x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Errorf("a request through A changed B's request: %+v", row)
	}
	// A's own list does not show it, and the team's list of B does.
	list := body(t, x.send(owner, http.MethodGet, rrPath(x.a, false, ""), nil))
	if len(list["review_requests"].([]any)) != 0 {
		t.Errorf("A's list shows B's request: %v", list)
	}
	// Positive control: the same request on B's path, by B's Manager and the Platform Owner.
	hxExpect(t, "B's own read", x.send(bUser, http.MethodGet, rrPath(x.b, false, "/"+rid.String()), nil), http.StatusOK, "")
	hxExpect(t, "team read of B", x.send(po, http.MethodGet, rrPath(x.b, true, "/"+rid.String()), nil), http.StatusOK, "")
	hxExpect(t, "B's own decision", x.send(bUser, http.MethodPost, rrPath(x.b, false, "/"+rid.String()+"/decisions"), dec), http.StatusNoContent, "")
	if row := x.f.row(rid); row.State != "completed" {
		t.Errorf("B's own decision left the request %s", row.State)
	}
}

// TestCancelHidesFromRestaurant: the restaurant sees sent and closed requests
// only: a draft and a cancelled request are not in its list and are 404 by ID;
// the team still sees them, and a decision on a cancelled request is 409.
func TestCancelHidesFromRestaurant(t *testing.T) {
	x := newRhx(t)
	owner, po := x.restaurantClient(x.owner), x.adminClient(x.platformOwner)
	d := x.f.target("draft")
	draft := x.f.mustCreate("Draft review", d.ID)
	sent, ds := x.sentRequest("Sent review", "awaiting_approval")

	ids := func(c *hxClient, admin bool) []string {
		m := body(t, x.send(c, http.MethodGet, rrPath(x.a, admin, ""), nil))
		var out []string
		for _, r := range m["review_requests"].([]any) {
			out = append(out, r.(map[string]any)["title"].(string))
		}
		slices.Sort(out)
		return out
	}
	if got := ids(owner, false); !slices.Equal(got, []string{"Sent review"}) {
		t.Errorf("restaurant list %v: a draft is not shown", got)
	}
	if got := ids(po, true); !slices.Equal(got, []string{"Draft review", "Sent review"}) {
		t.Errorf("team list %v", got)
	}
	hxExpect(t, "draft read by the restaurant", x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+draft.ID.String()), nil), http.StatusNotFound, "not_found")
	hxExpect(t, "decision on a draft by the restaurant", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+draft.ID.String()+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": x.f.targetID(draft.ID, d.ID), "decision": "approved", "content_sha256": hex(d.SHA256)}}}), http.StatusNotFound, "not_found")
	hxExpect(t, "draft read by the team", x.send(po, http.MethodGet, rrPath(x.a, true, "/"+draft.ID.String()), nil), http.StatusOK, "")
	if row := x.f.row(draft.ID); row.FirstViewedAt != nil {
		t.Error("a refused read marked the draft viewed")
	}

	// A request cancelled while it was still a draft was never shown: the restaurant's
	// decision on it is 404, as for a draft, and does not tell it exists.
	if err := x.f.cancel(draft.ID, time.Now()); err != nil {
		t.Fatal(err)
	}
	hxExpect(t, "decision on a request cancelled as a draft", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+draft.ID.String()+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": x.f.targetID(draft.ID, d.ID), "decision": "approved", "content_sha256": hex(d.SHA256)}}}), http.StatusNotFound, "not_found")
	hxExpect(t, "read of a request cancelled as a draft", x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+draft.ID.String()), nil), http.StatusNotFound, "not_found")
	hxExpect(t, "team read of it", x.send(po, http.MethodGet, rrPath(x.a, true, "/"+draft.ID.String()), nil), http.StatusOK, "")

	// Cancel the sent request through the route.
	hxExpect(t, "cancel", x.send(po, http.MethodPost, rrPath(x.a, true, "/"+sent.ID.String()+"/cancel"), map[string]any{"version": sent.Version}), http.StatusNoContent, "")
	if got := ids(owner, false); len(got) != 0 {
		t.Errorf("restaurant list after the cancel %v", got)
	}
	hxExpect(t, "cancelled read by the restaurant", x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+sent.ID.String()), nil), http.StatusNotFound, "not_found")
	if got := ids(po, true); !slices.Equal(got, []string{"Draft review", "Sent review"}) {
		t.Errorf("team list after the cancel %v", got)
	}
	m := body(t, x.send(po, http.MethodGet, rrPath(x.a, true, "/"+sent.ID.String()), nil))
	if m["state"] != "cancelled" || m["pending_count"] != float64(1) || m["targets"].([]any)[0].(map[string]any)["decision"] != "pending" {
		t.Errorf("team read of the cancelled request %v: targets keep their state", m)
	}
	hxExpect(t, "decision on the cancelled request", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+sent.ID.String()+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": x.f.targetID(sent.ID, ds[0].ID), "decision": "approved", "content_sha256": hex(ds[0].SHA256)}}}), http.StatusConflict, "review_closed")
	if x.state(ds[0].ID) != "awaiting_approval" {
		t.Error("the refused decision changed the revision")
	}
}

// TestFirstViewRecordedOnceByRestaurantUser: the first open by a restaurant user
// with content.approve sets first_viewed_at and records review_request.viewed
// once; an internal open sets nothing; Staff is refused.
func TestFirstViewRecordedOnceByRestaurantUser(t *testing.T) {
	x := newRhx(t)
	owner, manager, staff, po := x.restaurantClient(x.owner), x.restaurantClient(x.manager), x.restaurantClient(x.other), x.adminClient(x.platformOwner)
	r, _ := x.sentRequest("Weekly review", "awaiting_approval")
	url := rrPath(x.a, false, "/"+r.ID.String())

	m := body(t, x.send(po, http.MethodGet, rrPath(x.a, true, "/"+r.ID.String()), nil))
	if m["first_viewed_at"] != nil || x.f.row(r.ID).FirstViewedAt != nil || len(x.events("review_request.viewed", r.ID)) != 0 {
		t.Errorf("an internal open set the first view: %v", m["first_viewed_at"])
	}
	hxExpect(t, "Staff", x.send(staff, http.MethodGet, url, nil), http.StatusForbidden, "forbidden_capability")
	if x.f.row(r.ID).FirstViewedAt != nil {
		t.Error("a refused open set the first view")
	}

	first := body(t, x.send(owner, http.MethodGet, url, nil))
	if first["first_viewed_at"] == nil {
		t.Error("the response of the first open has no first_viewed_at")
	}
	row := x.f.row(r.ID)
	if row.FirstViewedAt == nil {
		t.Fatal("the first open by the Owner did not set first_viewed_at")
	}
	ev := x.events("review_request.viewed", r.ID)
	if len(ev) != 1 || ev[0]["first_view"] != true || ev[0]["seconds_since_sent"].(float64) < 3590 {
		t.Errorf("review_request.viewed %v", ev)
	}
	for _, c := range []*hxClient{owner, manager} {
		again := body(t, x.send(c, http.MethodGet, url, nil))
		if again["first_viewed_at"] == nil {
			t.Error("a later open lost first_viewed_at")
		}
	}
	if x.f.row(r.ID).FirstViewedAt == nil || !x.f.row(r.ID).FirstViewedAt.Equal(*row.FirstViewedAt) || len(x.events("review_request.viewed", r.ID)) != 1 {
		t.Error("a later open changed the first view or recorded another event")
	}
}

// TestReviewQueueAcrossRestaurants: the queue lists the requests of every
// restaurant for the team (design note 13) with the assignee filter and the
// state; Support and the Photographer are refused (403); a restaurant user has no
// such route.
func TestReviewQueueAcrossRestaurants(t *testing.T) {
	x := newRhx(t)
	admin, adminB, po := x.adminClient(x.admin), x.adminClient(x.adminB), x.adminClient(x.platformOwner)
	a1, a2 := x.f.target("awaiting_approval"), x.f.target("draft")
	me, other := x.admin, x.adminB
	mine, err := x.f.create(x.admin, "Mine", &me, a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	x.f.mustCreate("Unassigned", a2.ID)
	closed, err := x.f.create(x.admin, "Closed", &other, a1.ID)
	if err != nil {
		t.Fatal(err)
	}
	x.f.mustSend(mine, t0.Add(time.Hour))
	if err := x.f.cancel(mine.ID, t0.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	x.f.mustSend(closed, t0.Add(3*time.Hour))
	if _, err := x.f.decideAsOwner(closed.ID, []content.Decision{x.f.approve(closed.ID, a1)}, t0.Add(4*time.Hour)); err != nil {
		t.Fatal(err)
	}
	_, revsB := x.item(x.b, -1, "draft")
	inB := uuid.New()
	x.exec(`INSERT INTO review_requests (id, restaurant_id, title, created_by, assigned_to, target_count, pending_count) VALUES ($1, $2, 'In B', $3, $3, 1, 1)`, inB, x.b, x.admin)
	x.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256) VALUES ($1, $2, $3, 'item_revision', $4, decode(repeat('ab', 32), 'hex'))`, uuid.New(), x.b, inB, revsB[0])

	titles := func(c *hxClient, query string) []string {
		t.Helper()
		m := body(t, x.send(c, http.MethodGet, "/api/admin/review-requests"+query, nil))
		var out []string
		for _, r := range m["review_requests"].([]any) {
			row := r.(map[string]any)
			out = append(out, fmt.Sprintf("%s@%s", row["title"], row["restaurant_name"]))
		}
		slices.Sort(out)
		return out
	}
	for _, tc := range []struct {
		who   *hxClient
		query string
		want  []string
	}{
		{admin, "", []string{"In B@Bistro B", "Unassigned@Bistro A"}},
		{admin, "?assignee=me", []string{"In B@Bistro B"}},
		{admin, "?assignee=unassigned", []string{"Unassigned@Bistro A"}},
		{admin, "?assignee=any&state=open", []string{"In B@Bistro B", "Unassigned@Bistro A"}},
		{admin, "?state=closed", []string{"Closed@Bistro A", "Mine@Bistro A"}},
		{admin, "?assignee=me&state=closed", []string{"Mine@Bistro A"}},
		{adminB, "?assignee=me&state=closed", []string{"Closed@Bistro A"}},
		{po, "?assignee=me", nil},
	} {
		if got := titles(tc.who, tc.query); !slices.Equal(got, tc.want) {
			t.Errorf("queue %q: %v, want %v", tc.query, got, tc.want)
		}
	}
	// A row carries the restaurant, the assignee and the counts.
	m := body(t, x.send(admin, http.MethodGet, "/api/admin/review-requests?assignee=me&state=closed", nil))
	row := m["review_requests"].([]any)[0].(map[string]any)
	if row["restaurant_id"] != x.a.String() || row["assignee_name"] != "Test User" || row["state"] != "cancelled" || row["pending_count"] != float64(1) || row["target_count"] != float64(1) {
		t.Errorf("queue row %v", row)
	}
	for _, bad := range []string{"?assignee=everyone", "?state=all", "?assignee=%00"} {
		hxExpect(t, "queue "+bad, x.send(admin, http.MethodGet, "/api/admin/review-requests"+bad, nil), http.StatusBadRequest, "invalid_request")
	}
	// Support and the Photographer do not hold content.review.
	for name, who := range map[string]uuid.UUID{"support": x.support, "photographer": x.photographer} {
		hxExpect(t, name, x.send(x.adminClient(who), http.MethodGet, "/api/admin/review-requests", nil), http.StatusForbidden, "forbidden_capability")
		hxExpect(t, name+" assignees", x.send(x.adminClient(who), http.MethodGet, "/api/admin/review-assignees", nil), http.StatusForbidden, "forbidden_capability")
	}
	// Assigned restaurants only: with that mode the queue shows the user's own restaurants.
	x.exec(`UPDATE platform_settings SET internal_access_mode = 'assigned_restaurants'`)
	x.exec(`INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, x.admin, x.a)
	if got := titles(admin, "?state=open"); !slices.Equal(got, []string{"Unassigned@Bistro A"}) {
		t.Errorf("queue in assigned mode: %v, want restaurant A's requests only", got)
	}
	// The assignees are the holders of content.review.
	as := body(t, x.send(admin, http.MethodGet, "/api/admin/review-assignees", nil))["assignees"].([]any)
	var got []string
	for _, a := range as {
		got = append(got, a.(map[string]any)["id"].(string))
	}
	want := []string{x.admin.String(), x.adminB.String(), x.platformOwner.String()}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("assignees %v, want %v", got, want)
	}
}

// TestReviewRequestRoutes walks a request through the routes: create, edit, send
// (the Notifier gets the Owner and the Manager), read as the Owner (content,
// hash, approved content, changed fields, prices), decide (the Notifier gets the
// editors of the revision sent back), and the refusals of each.
func TestReviewRequestRoutes(t *testing.T) {
	x := newRhx(t)
	po, owner := x.adminClient(x.platformOwner), x.restaurantClient(x.owner)
	// Two revisions: a first one (no approved content), and a change of an approved item.
	item, d1 := x.revisionOf(x.a, x.manager, false, plain, content.StateDraft)
	_ = item
	item2, d2 := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	_ = item2

	hxExpect(t, "create without a title", x.send(po, http.MethodPost, rrPath(x.a, true, ""), map[string]any{"revision_ids": []any{d1.ID}}), http.StatusUnprocessableEntity, "validation")
	assignee := x.admin
	rec := x.send(po, http.MethodPost, rrPath(x.a, true, ""), map[string]any{"title": "  Weekly review ", "assigned_to": assignee, "revision_ids": []any{d1.ID, d2.ID}})
	hxExpect(t, "create", rec, http.StatusCreated, "")
	r := body(t, rec)
	id := r["id"].(string)
	if r["state"] != "draft" || r["title"] != "Weekly review" || r["assigned_to"] != assignee.String() || r["version"] != float64(1) || r["target_count"] != float64(2) || r["pending_count"] != float64(2) {
		t.Errorf("created request %v", r)
	}
	hxExpect(t, "create with a bad assignee", x.send(po, http.MethodPost, rrPath(x.a, true, ""),
		map[string]any{"title": "x", "assigned_to": x.owner, "revision_ids": []any{d1.ID}}), http.StatusUnprocessableEntity, "validation")
	if got := hxFieldErrors(t, x.send(po, http.MethodPost, rrPath(x.a, true, ""), map[string]any{"title": "x", "assigned_to": x.owner, "revision_ids": []any{d1.ID}})); got["assigned_to"] != "assignee_invalid" {
		t.Errorf("field errors %v", got)
	}
	hxExpect(t, "create with unknown fields", x.send(po, http.MethodPost, rrPath(x.a, true, ""), map[string]any{"title": "x", "restaurant_id": x.b, "revision_ids": []any{d1.ID}}), http.StatusBadRequest, "invalid_request")

	// Edit: the version is required; a stale one is a conflict that is logged.
	hxExpect(t, "patch without a version", x.send(po, http.MethodPatch, rrPath(x.a, true, "/"+id), map[string]any{"title": "x"}), http.StatusBadRequest, "invalid_request")
	r = body(t, x.send(po, http.MethodPatch, rrPath(x.a, true, "/"+id), map[string]any{"version": 1, "title": "Renamed", "assigned_to": nil}))
	if r["title"] != "Renamed" || r["assigned_to"] != nil || r["version"] != float64(2) {
		t.Errorf("patched request %v", r)
	}
	hxExpect(t, "stale patch", x.send(po, http.MethodPatch, rrPath(x.a, true, "/"+id), map[string]any{"version": 1, "title": "Stale"}), http.StatusConflict, "version_conflict")
	if !strings.Contains(x.logs.String(), `"event":"edit.conflict_detected"`) || !strings.Contains(x.logs.String(), `"target_type":"review_request"`) {
		t.Error("the stale edit did not log edit.conflict_detected for the review request")
	}
	hxExpect(t, "stale send", x.send(po, http.MethodPost, rrPath(x.a, true, "/"+id+"/send"), map[string]any{"version": 1}), http.StatusConflict, "version_conflict")
	hxExpect(t, "send without a version", x.send(po, http.MethodPost, rrPath(x.a, true, "/"+id+"/send"), map[string]any{}), http.StatusBadRequest, "invalid_request")

	hxExpect(t, "send", x.send(po, http.MethodPost, rrPath(x.a, true, "/"+id+"/send"), map[string]any{"version": 2}), http.StatusNoContent, "")
	reqID := uuid.MustParse(id)
	x.notes.mu.Lock()
	sentCalls := slices.Clone(x.notes.sent)
	x.notes.mu.Unlock()
	if len(sentCalls) != 1 || sentCalls[0].Request != reqID || sentCalls[0].Restaurant != x.a || len(sentCalls[0].Users) != 2 ||
		!slices.Contains(sentCalls[0].Users, x.owner) || !slices.Contains(sentCalls[0].Users, x.manager) {
		t.Errorf("notifier after the send: %+v, want the Owner and the Manager", sentCalls)
	}
	hxExpect(t, "second send", x.send(po, http.MethodPost, rrPath(x.a, true, "/"+id+"/send"), map[string]any{"version": 3}), http.StatusConflict, "review_state")

	// The Owner reads it.
	detail := body(t, x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+id), nil))
	targets := detail["targets"].([]any)
	if detail["state"] != "sent_to_owner" || detail["assigned_to"] != nil || len(targets) != 2 || detail["first_viewed_at"] == nil {
		t.Fatalf("detail %v", detail)
	}
	byRev := map[string]map[string]any{}
	for _, tg := range targets {
		m := tg.(map[string]any)
		byRev[m["revision_id"].(string)] = m
	}
	t1 := byRev[d1.ID.String()]
	if t1["content_sha256"] != hex(d1.SHA256) || t1["approved"] != nil || t1["decision"] != "pending" || t1["revision_state"] != "awaiting_approval" ||
		!slices.Contains(toStrings(t1["changed_fields"]), "name_en") || len(t1["prices"].([]any)) != 1 || t1["content"].(map[string]any)["name_en"] != "Masala Dosa" {
		t.Errorf("target 1 %v", t1)
	}

	// Decide: validation first (nothing is written), then approve one and send the other back.
	bad := map[string]any{"decisions": []any{map[string]any{"target_id": t1["target_id"], "decision": "maybe", "content_sha256": hex(d1.SHA256)}}}
	rec = x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"), bad)
	hxExpect(t, "bad decision", rec, http.StatusUnprocessableEntity, "validation")
	if got := hxFieldErrors(t, rec); got["decisions[0].decision"] != "decision_invalid" {
		t.Errorf("field errors %v", got)
	}
	hxExpect(t, "no decisions", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"), map[string]any{}), http.StatusBadRequest, "invalid_request")
	hxExpect(t, "malformed hash", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": t1["target_id"], "decision": "approved", "content_sha256": "ABC"}}}), http.StatusBadRequest, "invalid_request")
	hxExpect(t, "wrong hash", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": t1["target_id"], "decision": "approved", "content_sha256": strings.Repeat("0", 64)}}}), http.StatusConflict, "content_changed")
	hxExpect(t, "evidence from the Owner", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": t1["target_id"], "decision": "approved", "content_sha256": hex(d1.SHA256)}}, "evidence": hxEvidence(nil)}), http.StatusUnprocessableEntity, "validation")
	if x.f.row(reqID).Pending != 2 || x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Error("a refused decision wrote something")
	}
	t2 := byRev[d2.ID.String()]
	good := map[string]any{"decisions": []any{
		map[string]any{"target_id": t1["target_id"], "decision": "approved", "content_sha256": hex(d1.SHA256)},
		map[string]any{"target_id": t2["target_id"], "decision": "changes_requested", "content_sha256": hex(d2.SHA256), "comment": "Please add the portion."},
	}}
	hxExpect(t, "decide", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"), good), http.StatusNoContent, "")
	if row := x.f.row(reqID); row.State != "partially_completed" || row.Approved != 1 || row.Changes != 1 {
		t.Errorf("request %+v", row)
	}
	x.notes.mu.Lock()
	changes := slices.Clone(x.notes.changes)
	x.notes.mu.Unlock()
	if len(changes) != 1 || changes[0].Revision != d2.ID || !slices.Equal(changes[0].Users, []uuid.UUID{x.manager}) {
		t.Errorf("notifier after the decisions: %+v, want the editor of the revision sent back", changes)
	}
	hxExpect(t, "decide again", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+id+"/decisions"), good), http.StatusConflict, "review_closed")
	after := body(t, x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+id), nil))
	if after["state"] != "partially_completed" || after["closed_at"] == nil {
		t.Errorf("request after %v", after)
	}
	for _, tg := range after["targets"].([]any) {
		m := tg.(map[string]any)
		if m["revision_id"] == d2.ID.String() && (m["decision"] != "changes_requested" || m["comment"] != "Please add the portion." || m["revision_state"] != "changes_requested") {
			t.Errorf("target with changes requested %v", m)
		}
	}
	// The revision-level request-changes route also emails the editors.
	_, d3 := x.revisionOf(x.a, x.manager, false, plain, content.StateAwaitingApproval)
	hxExpect(t, "request changes on a revision", x.send(owner, http.MethodPost, hxApp(x.a, "/revisions/"+d3.ID.String()+"/request-changes"),
		map[string]any{"content_sha256": hex(d3.SHA256), "comment": "Add a photo."}), http.StatusNoContent, "")
	x.notes.mu.Lock()
	n := len(x.notes.changes)
	last := x.notes.changes[n-1]
	x.notes.mu.Unlock()
	if n != 2 || last.Revision != d3.ID || !slices.Equal(last.Users, []uuid.UUID{x.manager}) {
		t.Errorf("notifier after a revision-level request: %+v", last)
	}
}

// TestReviewDecisionsOnBehalfRoute: the team's decisions on the restaurant's
// behalf need evidence and a user who did not edit the content.
func TestReviewDecisionsOnBehalfRoute(t *testing.T) {
	x := newRhx(t)
	po, admin := x.adminClient(x.platformOwner), x.adminClient(x.admin)
	r, ds := x.sentRequest("Weekly review", "awaiting_approval", "awaiting_approval")
	dec := func(d content.Draft, kind string) map[string]any {
		m := map[string]any{"target_id": x.f.targetID(r.ID, d.ID), "decision": kind, "content_sha256": hex(d.SHA256)}
		if kind == "changes_requested" {
			m["comment"] = "The Owner asked for a photo."
		}
		return m
	}
	path := rrPath(x.a, true, "/"+r.ID.String()+"/decisions")
	both := []any{dec(ds[0], "approved"), dec(ds[1], "changes_requested")}

	rec := x.send(po, http.MethodPost, path, map[string]any{"decisions": both})
	hxExpect(t, "no evidence", rec, http.StatusUnprocessableEntity, "validation")
	if got := hxFieldErrors(t, rec); got["evidence"] != "evidence_required" {
		t.Errorf("field errors %v", got)
	}
	rec = x.send(po, http.MethodPost, path, map[string]any{"decisions": both, "evidence": hxEvidence(&x.other)}) // Staff did not agree
	hxExpect(t, "agreed by Staff", rec, http.StatusUnprocessableEntity, "validation")
	if got := hxFieldErrors(t, rec); got["evidence.agreed_by_user_id"] != "agreed_by_invalid" {
		t.Errorf("field errors %v", got)
	}
	if x.f.row(r.ID).Pending != 2 {
		t.Error("a refused batch wrote something")
	}
	hxExpect(t, "decide on behalf", x.send(po, http.MethodPost, path, map[string]any{"decisions": both, "evidence": hxEvidence(&x.owner)}), http.StatusNoContent, "")
	recs := x.approvals(ds[0].ID)
	if row := x.f.row(r.ID); row.State != "partially_completed" || len(recs) != 1 || recs[0].Capacity != "menuly_on_behalf" || recs[0].Approver != x.platformOwner || recs[0].ReviewTarget == nil {
		t.Errorf("request %+v, approvals %+v", row, recs)
	}
	_ = admin
}

// TestReadOnlyRestaurantRefusesReviewDecisions: while the restaurant's dashboard
// access is read-only, deciding is 403 restaurant_read_only and nothing changes;
// reading the requests is allowed.
func TestReadOnlyRestaurantRefusesReviewDecisions(t *testing.T) {
	x := newRhx(t)
	r, ds := x.sentRequest("Weekly review", "awaiting_approval")
	x.exec(`UPDATE restaurants SET dashboard_access = 'read_only', dashboard_access_reason = 'trial_ended' WHERE id = $1`, x.a)
	owner := x.restaurantClient(x.owner)
	hxExpect(t, "list", x.send(owner, http.MethodGet, rrPath(x.a, false, ""), nil), http.StatusOK, "")
	hxExpect(t, "read", x.send(owner, http.MethodGet, rrPath(x.a, false, "/"+r.ID.String()), nil), http.StatusOK, "")
	hxExpect(t, "decide", x.send(owner, http.MethodPost, rrPath(x.a, false, "/"+r.ID.String()+"/decisions"),
		map[string]any{"decisions": []any{map[string]any{"target_id": x.f.targetID(r.ID, ds[0].ID), "decision": "approved", "content_sha256": hex(ds[0].SHA256)}}}), http.StatusForbidden, "restaurant_read_only")
	if x.state(ds[0].ID) != "awaiting_approval" || x.n(`SELECT count(*) FROM approvals`) != 0 {
		t.Error("a decision was written while the restaurant is read-only")
	}
}

// TestDecisionsBodyHoldsAFullRequest (review finding R4): a batch of 300
// decisions, the most a request holds, with the team's evidence, is read and
// checked (here 422 target_unknown for the made-up targets), never refused as
// too large; 301 decisions are 422 too_many_decisions.
func TestDecisionsBodyHoldsAFullRequest(t *testing.T) {
	x := newRhx(t)
	r, ds := x.sentRequest("Menu review", "awaiting_approval")
	po := x.adminClient(x.platformOwner)
	real := x.f.targetID(r.ID, ds[0].ID)
	batch := func(n int) map[string]any {
		decisions := make([]any, 0, n)
		decisions = append(decisions, map[string]any{"target_id": real, "decision": "approved", "content_sha256": hex(ds[0].SHA256)})
		for len(decisions) < n {
			decisions = append(decisions, map[string]any{"target_id": uuid.New(), "decision": "approved", "content_sha256": hex(ds[0].SHA256)})
		}
		ev := hxEvidence(&x.owner)
		ev["note"] = strings.Repeat("ಒ", content.MaxEvidenceNoteChars) // the longest note, 3 bytes a character
		return map[string]any{"decisions": decisions, "evidence": ev}
	}
	path := rrPath(x.a, true, "/"+r.ID.String()+"/decisions")
	rec := x.send(po, http.MethodPost, path, batch(content.MaxReviewTargets))
	hxExpect(t, "300 decisions", rec, http.StatusUnprocessableEntity, "validation")
	if errs, _ := body(t, rec)["errors"].(map[string]any); errs["decisions[1].target_id"] != "target_unknown" {
		t.Errorf("300 decisions: errors %v, want decisions[1].target_id target_unknown", errs)
	}
	rec = x.send(po, http.MethodPost, path, batch(content.MaxReviewTargets+1))
	hxExpect(t, "301 decisions", rec, http.StatusUnprocessableEntity, "validation")
	if errs, _ := body(t, rec)["errors"].(map[string]any); errs["decisions"] != "too_many_decisions" {
		t.Errorf("301 decisions: errors %v, want decisions too_many_decisions", errs)
	}
	if row := x.f.row(r.ID); row.Pending != 1 {
		t.Errorf("a refused batch decided something: %+v", row)
	}
}
