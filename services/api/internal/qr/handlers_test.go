package qr_test

// Reading and downloading a restaurant's code from both dashboards.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/httpx/openapitest"
	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/qrsvg"
)

func (e *env) user(kind string) uuid.UUID {
	e.t.Helper()
	e.n++
	id := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, $2, 'Test User', $3, 'active')`,
		id, fmt.Sprintf("user%d@example.test", e.n), kind)
	return id
}

// restaurantUser adds a restaurant user holding role at rest, with a session.
func (e *env) restaurantUser(rest uuid.UUID, role string) *client {
	e.t.Helper()
	u := e.user("restaurant")
	e.exec(`INSERT INTO restaurant_memberships (id, restaurant_id, user_id, role_id, is_owner, status) VALUES ($1, $2, $3, $4, $5, 'active')`,
		uuid.New(), rest, u, e.roles[role], role == "owner")
	return e.session(u, identity.AppRestaurant)
}

// internalUser adds an internal user holding role, with a complete session.
func (e *env) internalUser(role string) *client {
	e.t.Helper()
	u := e.user("internal")
	e.exec(`INSERT INTO internal_role_assignments (user_id, role_id) VALUES ($1, $2)`, u, e.roles[role])
	return e.session(u, identity.AppAdmin)
}

type client struct {
	user uuid.UUID
	app  identity.App
	raw  string
	csrf string
	// request is sent as the change request of a team member (D-144).
	request string
}

func (e *env) session(user uuid.UUID, app identity.App) *client {
	e.t.Helper()
	var raw string
	var s identity.Session
	err := db.InTx(context.Background(), e.d.Pools.Tenant, func(tx pgx.Tx) (err error) {
		raw, s, err = e.sessions.Create(context.Background(), tx, user, app, "desktop")
		if err != nil {
			return err
		}
		raw, s, err = e.sessions.Rotate(context.Background(), tx, s, true)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &client{user: user, app: app, raw: raw, csrf: identity.CSRFToken(e.keys, s.ID)}
}

func hostOf(app identity.App) string {
	if app == identity.AppAdmin {
		return "admin." + testDomain
	}
	return "app." + testDomain
}

// send calls the API as c and checks the response against the contract.
func (e *env) send(c *client, method, path string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			e.t.Fatal(err)
		}
	}
	req := httptest.NewRequestWithContext(e.t.Context(), method, path, &buf)
	req.Host = hostOf(c.app)
	req.RemoteAddr = "192.0.2.10:40000"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
	if method != http.MethodGet {
		req.Header.Set("Origin", "https://"+hostOf(c.app))
		req.Header.Set("X-Menuly-CSRF", c.csrf)
	}
	if c.request != "" {
		req.Header.Set("X-Menuly-Change-Request", c.request)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	openapitest.Check(e.t, req, rec)
	return rec
}

func code(rec *httptest.ResponseRecorder) string {
	var p struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &p)
	return p.Code
}

func expect(t *testing.T, name string, rec *httptest.ResponseRecorder, status int, problem string) {
	t.Helper()
	if rec.Code != status || (problem != "" && code(rec) != problem) {
		t.Fatalf("%s: status %d code %q, want %d %q (body %s)", name, rec.Code, code(rec), status, problem, rec.Body.String())
	}
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q is not a JSON object: %v", rec.Body.String(), err)
	}
	return m
}

// events returns the payloads of the restaurant's audit events called name,
// oldest first.
func (e *env) events(name string, rest uuid.UUID) []map[string]any {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(),
		`SELECT payload FROM audit_logs WHERE event_name = $1 AND restaurant_id = $2 ORDER BY occurred_at, event_id`, name, rest)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []map[string]any
	for rows.Next() {
		var p map[string]any
		if err := rows.Scan(&p); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func appPath(rest uuid.UUID, tail string) string { return "/api/restaurants/" + rest.String() + tail }

func adminPath(rest uuid.UUID, tail string) string {
	return "/api/admin/restaurants/" + rest.String() + tail
}

// link reads the address the restaurant's code holds.
func (e *env) link(c *client, path string) string {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, path, nil)
	expect(e.t, "read the code", rec, http.StatusOK, "")
	link, _ := decode(e.t, rec)["url"].(string)
	return link
}

func TestEveryRoleReadsAndDownloadsTheCode(t *testing.T) {
	e := newEnv(t)
	want := "https://" + testDomain + "/q/" + e.codeOf(restA)
	users := map[string]*client{}
	for _, role := range []string{"owner", "manager", "staff"} {
		users[role] = e.restaurantUser(restA, role)
	}
	users["platform_owner"] = e.internalUser("platform_owner")
	for role, c := range users {
		base := appPath(restA, "/qr")
		if c.app == identity.AppAdmin {
			base = adminPath(restA, "/qr")
		}
		if got := e.link(c, base); got != want {
			t.Errorf("%s: url %q, want %q", role, got, want)
		}
		for format, contentType := range map[string]string{"png": "image/png", "svg": "image/svg+xml"} {
			shown := e.send(c, http.MethodGet, base+"/image?format="+format, nil)
			expect(t, role+" shows "+format, shown, http.StatusOK, "")
			if shown.Header().Get("Content-Type") != contentType || shown.Header().Get("Content-Disposition") != "" {
				t.Errorf("%s: shown %q %q", role, shown.Header().Get("Content-Type"), shown.Header().Get("Content-Disposition"))
			}
			saved := e.send(c, http.MethodGet, base+"/image?format="+format+"&download=1", nil)
			expect(t, role+" downloads "+format, saved, http.StatusOK, "")
			if got := saved.Header().Get("Content-Disposition"); got != `attachment; filename="menu-qr-alpha.`+format+`"` {
				t.Errorf("%s: disposition %q", role, got)
			}
			if !bytes.Equal(shown.Body.Bytes(), saved.Body.Bytes()) {
				t.Errorf("%s: the download differs from the shown image", role)
			}
		}
	}
}

func TestTheImageHoldsTheAddress(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	link := e.link(owner, appPath(restA, "/qr"))
	png, err := qrsvg.PNG(link, 2048)
	if err != nil {
		t.Fatal(err)
	}
	svg, err := qrsvg.SVG(link)
	if err != nil {
		t.Fatal(err)
	}
	for format, want := range map[string][]byte{"png": png, "svg": []byte(svg)} {
		rec := e.send(owner, http.MethodGet, appPath(restA, "/qr/image?format="+format), nil)
		if !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("the %s does not draw %s", format, link)
		}
	}
}

func TestTheCodeIsOfItsOwnRestaurantOnly(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	for _, path := range []string{"/qr", "/qr/image?format=png"} {
		expect(t, "another restaurant "+path, e.send(owner, http.MethodGet, appPath(restB, path), nil),
			http.StatusNotFound, "not_found")
	}
	photographer := e.internalUser("photographer")
	for _, path := range []string{"/qr", "/qr/image?format=png"} {
		expect(t, "photographer "+path, e.send(photographer, http.MethodGet, adminPath(restA, path), nil),
			http.StatusNotFound, "not_found")
	}
}

func TestOtherFormatsAreRefused(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	for _, query := range []string{"", "?format=pdf", "?format=PNG"} {
		expect(t, "format "+query, e.send(owner, http.MethodGet, appPath(restA, "/qr/image"+query), nil),
			http.StatusUnprocessableEntity, "validation")
	}
}

func TestEachDownloadIsRecorded(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	e.link(owner, appPath(restA, "/qr"))
	e.send(owner, http.MethodGet, appPath(restA, "/qr/image?format=png"), nil)
	if got := e.events("qr.downloaded", restA); len(got) != 0 {
		t.Fatalf("showing the code recorded %v", got)
	}
	e.send(owner, http.MethodGet, appPath(restA, "/qr/image?format=svg&download=1"), nil)
	got := e.events("qr.downloaded", restA)
	if len(got) != 1 || got[0]["format"] != "svg" {
		t.Fatalf("events %v", got)
	}
}
