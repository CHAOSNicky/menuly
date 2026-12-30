package publishing_test

// The API as the dashboards call it, on the two restaurants of env: the people
// of alpha, a Manager of bravo and the Menuly team, each with a session.

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/health"
	"github.com/chaosnicky/menuly/services/api/internal/httpserver"
	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

const testDomain = "menuly.localhost"

type client struct {
	user      uuid.UUID
	app       identity.App
	raw, csrf string
	request   string // the recorded request that the team's changes name; "": none
}

type apiEnv struct {
	*renderEnv
	h http.Handler
	// Owner, Manager and Staff of alpha, a Manager of bravo and the team.
	owner, manager, staff, stranger, admin, support, photographer *client
}

func newAPIEnv(t *testing.T) *apiEnv {
	t.Helper()
	a := &apiEnv{renderEnv: newRenderEnv(t)}
	ctx := context.Background()
	tx, err := a.d.Admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(ctx, tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	keys := identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")
	sessions := &identity.Sessions{}
	logger := slog.New(slog.DiscardHandler)
	routes, err := httpserver.APIRoutes(httpserver.Deps{Config: config.Config{Env: config.EnvTest, Domain: testDomain},
		Pools: a.d.Pools, Keys: keys, Sessions: sessions, Logger: logger, AuthBucket: identity.NewBucket(1e6, 1e6),
		PublicBucket: identity.NewBucket(1e6, 1e6), Storage: a.bucket, Now: func() time.Time { return a.clock }})
	if err != nil {
		t.Fatal(err)
	}
	a.h = httpserver.Handler(logger, health.New(logger, time.Second), routes)

	person := func(kind string) uuid.UUID {
		id := uuid.New()
		a.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Asha', $3, 'active')`,
			id, id.String()+"@example.test", kind)
		return id
	}
	member := func(rid, user uuid.UUID, role string) {
		a.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status)
			SELECT $1, $2, $3, id, key = 'owner', 'active' FROM roles WHERE key = $4`, uuid.New(), rid, user, role)
	}
	internal := func(role string) uuid.UUID {
		id := person("internal")
		a.exec(`INSERT INTO internal_role_assignments (user_id, role_id) SELECT $1, id FROM roles WHERE key = $2`, id, role)
		return id
	}
	session := func(user uuid.UUID, app identity.App) *client {
		t.Helper()
		var raw string
		var s identity.Session
		err := db.InTx(ctx, a.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
			if raw, s, err = sessions.Create(ctx, tx, user, app, "desktop"); err != nil {
				return err
			}
			raw, s, err = sessions.Rotate(ctx, tx, s, true)
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		return &client{user: user, app: app, raw: raw, csrf: identity.CSRFToken(keys, s.ID)}
	}

	manager, staff, stranger := person("restaurant"), person("restaurant"), person("restaurant")
	member(restA, a.user, "owner")
	member(restA, manager, "manager")
	member(restA, staff, "staff")
	member(restB, stranger, "manager")
	a.owner, a.manager = session(a.user, identity.AppRestaurant), session(manager, identity.AppRestaurant)
	a.staff, a.stranger = session(staff, identity.AppRestaurant), session(stranger, identity.AppRestaurant)
	a.admin = session(internal("menuly_admin"), identity.AppAdmin)
	a.support = session(internal("support"), identity.AppAdmin)
	a.photographer = session(internal("photographer"), identity.AppAdmin)
	return a
}

func host(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

// request is c's request with body as JSON, as its app sends it.
func (a *apiEnv) request(c *client, method, path string, body any) *http.Request {
	a.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			a.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(a.t.Context(), method, path, &buf)
	req.Host = host(c.app)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	req.Header.Set("Origin", "https://"+host(c.app))
	req.Header.Set("X-Menuly-CSRF", c.csrf)
	if c.request != "" {
		req.Header.Set("X-Menuly-Change-Request", c.request)
	}
	return req
}

// send calls the API as c; check holds the answer against the contract, which a
// route that does not exist is not in.
func (a *apiEnv) send(c *client, method, path string, body any, check bool) *httptest.ResponseRecorder {
	a.t.Helper()
	req := a.request(c, method, path, body)
	rec := httptest.NewRecorder()
	a.h.ServeHTTP(rec, req)
	if check {
		openapitest.Check(a.t, req, rec)
	}
	return rec
}

// expect sends and fails on another status or problem code.
func (a *apiEnv) expect(c *client, method, path string, body any, status int, problem string) map[string]any {
	a.t.Helper()
	rec := a.send(c, method, path, body, true)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != status || (problem != "" && out["code"] != problem) {
		a.t.Fatalf("%s %s: %d %s, want %d %s", method, path, rec.Code, rec.Body.String(), status, problem)
	}
	return out
}

func app(rid uuid.UUID, tail string) string { return "/api/restaurants/" + rid.String() + tail }
func adm(rid uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rid.String() + tail
}

// apiDish adds a dish through the API: the team's is a draft, the Owner's or a
// Manager's is approved at once.
func (a *apiEnv) apiDish(c *client, category uuid.UUID, name string) uuid.UUID {
	a.t.Helper()
	path := app(restA, "/items")
	if c.app == identity.AppAdmin {
		path = adm(restA, "/items")
	}
	body := a.expect(c, http.MethodPost, path, map[string]any{"category_id": category, "price_mode": "listed",
		"content": map[string]any{"name_en": name}, "prices": []map[string]any{{"amount_paise": 9000}}}, http.StatusCreated, "")
	return uuid.MustParse(body["id"].(string))
}

// preview reads what Publish would show, as c.
func (a *apiEnv) preview(c *client) map[string]any {
	a.t.Helper()
	return a.expect(c, http.MethodGet, app(restA, "/publications/preview"), nil, http.StatusOK, "")
}

// publishNow presses Publish for the menu as c sees it now.
func (a *apiEnv) publishNow(c *client) {
	a.t.Helper()
	sum := a.preview(c)["menu_sha256"]
	a.expect(c, http.MethodPost, app(restA, "/publications"), map[string]any{"menu_sha256": sum}, http.StatusAccepted, "")
}

func (a *apiEnv) current(c *client) map[string]any {
	a.t.Helper()
	return a.expect(c, http.MethodGet, app(restA, "/publications/current"), nil, http.StatusOK, "")
}

// renderJobs are the args of the waiting render jobs of the restaurant.
func (a *apiEnv) renderJobs(rid uuid.UUID) []string {
	a.t.Helper()
	return a.rows(`SELECT args::text FROM river.river_job WHERE kind = 'publishing.render' AND args->>'restaurant_id' = $1::uuid::text
		ORDER BY id`, rid)
}

// sendForApproval sends the team's menu of alpha and returns what the Owner
// reads.
func (a *apiEnv) sendForApproval() map[string]any {
	a.t.Helper()
	a.expect(a.admin, http.MethodPost, adm(restA, "/onboarding-approvals"), map[string]any{}, http.StatusCreated, "")
	return a.expect(a.owner, http.MethodGet, app(restA, "/onboarding-approvals/current"), nil, http.StatusOK, "")
}

// teamPhoto gives the dish a photo of the team that waits for the approval.
func (a *apiEnv) teamPhoto(item uuid.UUID) (version, asset uuid.UUID) {
	a.t.Helper()
	version, asset = uuid.New(), uuid.New()
	a.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'private', $3, $4)`, asset, restA, "test/"+asset.String(), a.admin.user)
	a.renditions(restA, asset)
	a.exec(`INSERT INTO photo_versions (id, restaurant_id, item_id, version_no, source, source_asset_id, content_sha256,
			integrity_checklist, state, created_by)
		SELECT $1, $2, $3, coalesce(max(version_no), 0) + 1, 'restaurant_original', $4, decode(repeat('cd', 32), 'hex'), '{}',
			'waiting', $5 FROM photo_versions WHERE item_id = $3`, version, restA, item, asset, a.admin.user)
	return version, asset
}

// teamBranding is a version of the branding that waits for the approval.
func (a *apiEnv) teamBranding(name string) uuid.UUID {
	a.t.Helper()
	id := uuid.New()
	a.exec(`INSERT INTO branding_revisions (id, restaurant_id, revision_no, template_key, display_name, effects, content_sha256,
			state, created_by)
		SELECT $1, $2, coalesce(max(revision_no), 0) + 1, 'blossom', $3, false, decode(repeat('12', 32), 'hex'), 'waiting', $4
		FROM branding_revisions WHERE restaurant_id = $2`, id, restA, name, a.admin.user)
	return id
}
