package teamchange_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// member adds an active restaurant user of rid holding the role and signs them
// in to the restaurant dashboard.
func (e *env) member(rid uuid.UUID, role string) *client {
	e.t.Helper()
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
		SELECT $1, $2, $3, id, $4, 'active' FROM roles WHERE key = $5`, uuid.New(), rid, u, role == "owner", role)
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, u, identity.AppRestaurant, "mobile")
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func (e *env) read(c *client, rid uuid.UUID, query string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequestWithContext(e.t.Context(), http.MethodGet, "/api/restaurants/"+rid.String()+"/notices"+query, nil)
	req.Host = "app." + domain
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Cookie", identity.CookieName(identity.AppRestaurant)+"="+c.raw)
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

type notice struct {
	Kind        string  `json:"kind"`
	SubjectType string  `json:"subject_type"`
	Name        *string `json:"name"`
	Detail      struct {
		Fields []string `json:"fields"`
		From   string   `json:"from"`
		To     string   `json:"to"`
	} `json:"detail"`
	MadeAt   time.Time `json:"made_at"`
	AskedBy  *string   `json:"asked_by"`
	AskedVia *string   `json:"asked_via"`
	AskedAt  *string   `json:"asked_at"`
}

type noticePage struct {
	Notices    []notice `json:"notices"`
	NextCursor *string  `json:"next_cursor"`
}

func page(t *testing.T, rec *httptest.ResponseRecorder) noticePage {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	var p noticePage
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func name(n notice) string {
	if n.Name == nil {
		return ""
	}
	return *n.Name
}

// menu gives rid a category with one dish and returns both.
func (e *env) menu(rid, team uuid.UUID, category, dish string) (cat, item uuid.UUID) {
	e.t.Helper()
	menu, cat, item, rev := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	e.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, rid)
	e.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, $4, 1)`, cat, rid, menu, category)
	e.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 1, 'on_request')`, item, rid, cat)
	e.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by, editors)
		VALUES ($1, $2, $3, 1, $4, decode(repeat('ab', 32), 'hex'), 'approved', $5, ARRAY[$5]::uuid[])`, rev, rid, item, dish, team)
	e.exec(`UPDATE menu_items SET approved_revision_id = $2 WHERE id = $1`, item, rev)
	return cat, item
}

// changed records a change of the team made minutes ago.
func (e *env) changed(rid, team uuid.UUID, request *uuid.UUID, kind, subjectType string, subject uuid.UUID, detail string, minutes int) {
	e.t.Helper()
	e.exec(`INSERT INTO team_changes (id, restaurant_id, change_request_id, event_id, kind, subject_type, subject_id, detail, made_by, made_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now() - make_interval(mins => $10))`,
		uuid.New(), rid, request, uuid.New(), kind, subjectType, subject, detail, team, minutes)
}

func TestNoticesList(t *testing.T) {
	e := newEnv(t)
	team := e.internal("menuly_admin")
	cat, item := e.menu(restA, team, "Breakfast", "Idli")
	_, other := e.menu(restB, team, "Lunch", "Thali")
	request := e.recorded(restA, team, time.Now().Add(-time.Hour))
	e.changed(restA, team, &request, "price", "item", item, `{"fields":["price"],"from":"4000","to":"4500"}`, 30)
	e.changed(restA, team, nil, "visibility", "category", cat, `{"fields":["visibility"]}`, 20)
	e.changed(restA, team, nil, "dietary", "item", item, `{"fields":["dietary"]}`, 10)
	e.changed(restA, team, &request, "settings", "restaurant", restA, `{}`, 5)
	e.changed(restB, team, nil, "text", "item", other, `{}`, 1)
	// The dish is named as it is now: its open version's name.
	e.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, state, created_by, editors)
		VALUES ($1, $2, $3, 2, 'Ghee Idli', decode(repeat('cd', 32), 'hex'), 'draft', $4, ARRAY[$4]::uuid[])`, uuid.New(), restA, item, team)

	owner := e.member(restA, "owner")
	got := page(t, e.read(owner, restA, ""))
	var kinds, names []string
	for _, n := range got.Notices {
		kinds, names = append(kinds, n.Kind), append(names, name(n))
	}
	if want := []string{"settings", "dietary", "visibility", "price"}; !slices.Equal(kinds, want) {
		t.Fatalf("kinds %v, want %v newest first", kinds, want)
	}
	if want := []string{"", "Ghee Idli", "Breakfast", "Ghee Idli"}; !slices.Equal(names, want) {
		t.Errorf("names %q, want %q", names, want)
	}
	price := got.Notices[3]
	if price.AskedBy == nil || *price.AskedBy != "The Owner" || price.AskedVia == nil || *price.AskedVia != "phone" || price.AskedAt == nil {
		t.Errorf("who asked: %+v", price)
	}
	if price.Detail.From != "4000" || price.Detail.To != "4500" || !slices.Equal(price.Detail.Fields, []string{"price"}) {
		t.Errorf("what changed: %+v", price.Detail)
	}
	if hide := got.Notices[2]; hide.AskedBy != nil || hide.AskedVia != nil || hide.AskedAt != nil {
		t.Errorf("a hide without a request names an asker: %+v", hide)
	}
	if got.NextCursor != nil {
		t.Errorf("a next page of four notices: %q", *got.NextCursor)
	}

	for what, c := range map[string]struct {
		client *client
		status int
	}{
		"manager":                  {e.member(restA, "manager"), http.StatusOK},
		"staff":                    {e.member(restA, "staff"), http.StatusForbidden},
		"another restaurant's one": {e.member(restB, "owner"), http.StatusNotFound},
	} {
		if rec := e.read(c.client, restA, ""); rec.Code != c.status {
			t.Errorf("%s: status %d, want %d: %s", what, rec.Code, c.status, rec.Body)
		}
	}
}

func TestNoticesPages(t *testing.T) {
	e := newEnv(t)
	team := e.internal("menuly_admin")
	cat, _ := e.menu(restA, team, "Breakfast", "Idli")
	for i := range 25 {
		// Two changes share a time, across the page's edge too.
		e.exec(`INSERT INTO team_changes (id, restaurant_id, event_id, kind, subject_type, subject_id, made_by, made_at)
			VALUES ($1, $2, $3, 'text', 'category', $4, $5, '2026-12-01T10:00:00Z'::timestamptz + make_interval(mins => $6))`,
			uuid.New(), restA, uuid.New(), cat, team, i/2)
	}
	owner := e.member(restA, "owner")
	first := page(t, e.read(owner, restA, ""))
	if len(first.Notices) != teamchange.NoticePageSize || teamchange.NoticePageSize != 20 || first.NextCursor == nil {
		t.Fatalf("first page: %d notices, cursor %v", len(first.Notices), first.NextCursor)
	}
	second := page(t, e.read(owner, restA, "?cursor="+*first.NextCursor))
	if len(second.Notices) != 5 || second.NextCursor != nil {
		t.Fatalf("second page: %d notices, cursor %v", len(second.Notices), second.NextCursor)
	}
	if second.Notices[0].MadeAt.After(first.Notices[19].MadeAt) {
		t.Error("the second page is newer than the first")
	}
	if rec := e.read(owner, restA, "?cursor=nonsense"); rec.Code != http.StatusBadRequest {
		t.Errorf("a malformed cursor: status %d", rec.Code)
	}
}
