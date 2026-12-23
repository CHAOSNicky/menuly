package tenancy_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

func switchesPath(rest uuid.UUID) string { return restaurantPath(rest) + "/role-switches" }

func adminSwitchesPath(rest uuid.UUID) string { return adminRestaurant(rest) + "/role-switches" }

type switchJSON struct {
	Key       string `json:"key"`
	Role      string `json:"role"`
	IsOn      bool   `json:"is_on"`
	Available bool   `json:"available"`
}

func (e *memberEnv) switches(c *client, path string) map[string]switchJSON {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, path, nil)
	expect(e.t, "list switches", rec, http.StatusOK, "")
	var out struct {
		Switches []switchJSON `json:"switches"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatal(err)
	}
	m := map[string]switchJSON{}
	for _, s := range out.Switches {
		m[s.Key] = s
	}
	return m
}

func (e *memberEnv) setSwitch(c *client, rest uuid.UUID, key string, on bool) {
	e.t.Helper()
	expect(e.t, "set "+key, e.send(c, http.MethodPut, switchesPath(rest)+"/"+key, map[string]any{"is_on": on, "from": !on}),
		http.StatusOK, "")
}

// The four switches that have capabilities today, each with a request of the
// role it limits. allowed is the answer when the capability is held: the
// request is incomplete or names nothing, so nothing is written.
var switchProbes = []struct {
	key, role, method, path string
	allowed                 int
}{
	{"manager.members", "manager", http.MethodGet, "/members", http.StatusOK},
	{"manager.details", "manager", http.MethodPut, "/profile", http.StatusBadRequest},
	{"staff.prices", "staff", http.MethodPut, "/items/00000000-0000-7000-8000-000000000001/prices", http.StatusBadRequest},
	{"staff.availability", "staff", http.MethodPatch, "/items/00000000-0000-7000-8000-000000000001/availability", http.StatusBadRequest},
	{"staff.availability", "staff", http.MethodPut, "/items/00000000-0000-7000-8000-000000000001/unavailable-display", http.StatusBadRequest},
}

func (e *memberEnv) probe(c *client, method, path string) int {
	e.t.Helper()
	var body any
	if method != http.MethodGet {
		body = map[string]any{}
	}
	rec := e.send(c, method, restaurantPath(restA)+path, body)
	if rec.Code == http.StatusForbidden && code(rec) != "forbidden_capability" {
		e.t.Fatalf("%s %s: 403 %q", method, path, code(rec))
	}
	return rec.Code
}

func TestSwitchOffRefusesNextRequest(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	clients := map[string]*client{}
	_, _, clients["manager"] = e.restaurantUser(restA, "manager")
	_, _, clients["staff"] = e.restaurantUser(restA, "staff")

	for _, p := range switchProbes {
		check := func(when string, want int) {
			t.Helper()
			if got := e.probe(clients[p.role], p.method, p.path); got != want {
				t.Fatalf("%s %s %s: status %d, want %d", p.key, when, p.path, got, want)
			}
		}
		check("on", p.allowed)
		e.setSwitch(owner, restA, p.key, false)
		check("off, same session", http.StatusForbidden)
		e.setSwitch(owner, restA, p.key, true)
		check("on again", p.allowed)
	}
}

func TestSwitchNeverAffectsOwner(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	for _, key := range []string{"manager.members", "manager.details", "staff.prices", "staff.availability"} {
		e.setSwitch(owner, restA, key, false)
	}
	for _, p := range switchProbes {
		if got := e.probe(owner, p.method, p.path); got != p.allowed {
			t.Errorf("owner %s %s: status %d, want %d", p.method, p.path, got, p.allowed)
		}
	}
}

func TestSwitchDefaultsWithoutRow(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	got := e.switches(owner, switchesPath(restA))
	want := []switchJSON{
		{"manager.members", "manager", true, true},
		{"manager.details", "manager", true, true},
		{"staff.prices", "staff", true, true},
		{"staff.availability", "staff", true, true},
		{"staff.orders", "staff", true, false},
		{"staff.bills", "staff", true, false},
		{"staff.sales", "staff", false, false},
	}
	if len(got) != len(want) {
		t.Fatalf("switches = %v", got)
	}
	for _, w := range want {
		if got[w.Key] != w {
			t.Errorf("%s = %+v, want %+v", w.Key, got[w.Key], w)
		}
	}
	if n := e.count(`SELECT count(*) FROM restaurant_role_switches`); n != 0 {
		t.Errorf("%d rows before any change", n)
	}
}

// The access check reads a member's capabilities with only the user set, no
// restaurant: it must see an "off" row there, or the switch would look "on".
func TestSwitchReadInUserScope(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	staff, _, _ := e.restaurantUser(restA, "staff")
	held := func() (n int) {
		t.Helper()
		err := db.InTenantTx(context.Background(), e.d.Pools.Tenant, db.Scope{UserID: staff}, func(tx pgx.Tx) error {
			return tx.QueryRow(context.Background(),
				`SELECT count(*) FROM member_capabilities WHERE user_id = $1 AND capability = 'catalog.price.update'`, staff).Scan(&n)
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if held() != 1 {
		t.Fatal("staff does not hold the price capability")
	}
	e.setSwitch(owner, restA, "staff.prices", false)
	if held() != 0 {
		t.Fatal("the switch is not seen in the user's scope")
	}
}

func TestSessionEndpointFollowsSwitch(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	_, _, staff := e.restaurantUser(restA, "staff")
	capabilities := func() []string {
		t.Helper()
		rec := e.send(staff, http.MethodGet, "/api/auth/session", nil)
		expect(t, "session", rec, http.StatusOK, "")
		var out struct {
			Memberships []struct {
				Capabilities []string `json:"capabilities"`
			} `json:"memberships"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out.Memberships) != 1 {
			t.Fatalf("session: %v %s", err, rec.Body.String())
		}
		return out.Memberships[0].Capabilities
	}
	if !slices.Contains(capabilities(), "catalog.price.update") {
		t.Fatal("price capability missing while on")
	}
	e.setSwitch(owner, restA, "staff.prices", false)
	if got := capabilities(); slices.Contains(got, "catalog.price.update") || !slices.Contains(got, "catalog.availability.update") {
		t.Fatalf("capabilities with staff.prices off = %v", got)
	}
}

func TestUnknownSwitchIs404(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	expect(t, "unknown", e.send(owner, http.MethodPut, switchesPath(restA)+"/staff.everything",
		map[string]any{"is_on": true, "from": false}), http.StatusNotFound, "not_found")
}

func TestConcurrentSwitchChangeConflicts(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	path := switchesPath(restA) + "/staff.prices"
	body := map[string]any{"is_on": false, "from": true}

	// Two people act on what they both saw: one wins, the other is told.
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = e.send(owner, http.MethodPut, path, body).Code
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
		t.Fatalf("codes = %v", codes)
	}
	expect(t, "stale", e.send(owner, http.MethodPut, path, body), http.StatusConflict, "version_conflict")
	if got := e.events("restaurant.role_switch_changed", restA); len(got) != 1 ||
		got[0]["switch_key"] != "staff.prices" || got[0]["from"] != true || got[0]["to"] != false {
		t.Fatalf("events = %v", got)
	}
	// Setting what is already set changes nothing and records nothing.
	expect(t, "same", e.send(owner, http.MethodPut, path, map[string]any{"is_on": false, "from": false}), http.StatusOK, "")
	if n := len(e.events("restaurant.role_switch_changed", restA)); n != 1 {
		t.Fatalf("%d events after a change to the same value", n)
	}
}

func TestSwitchInvalidBody(t *testing.T) {
	e := newMemberEnv(t)
	_, _, owner := e.restaurantUser(restA, "owner")
	for name, body := range map[string]any{"no from": map[string]any{"is_on": false}, "no is_on": map[string]any{"from": true}} {
		rec := e.send(owner, http.MethodPut, switchesPath(restA)+"/staff.prices", body)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid_request") {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body.String())
		}
	}
}

func TestRoleSwitchPermissions(t *testing.T) {
	e := newMemberEnv(t)
	_, _, manager := e.restaurantUser(restA, "manager")
	_, _, staff := e.restaurantUser(restA, "staff")
	body := map[string]any{"is_on": false, "from": true}

	for name, c := range map[string]*client{"manager": manager, "staff": staff} {
		expect(t, name+" list", e.send(c, http.MethodGet, switchesPath(restA), nil), http.StatusForbidden, "forbidden_capability")
		expect(t, name+" set", e.send(c, http.MethodPut, switchesPath(restA)+"/staff.prices", body), http.StatusForbidden, "forbidden_capability")
	}
	for _, role := range []string{"menuly_admin", "support", "photographer"} {
		c := e.internalUser(role)
		for name, rec := range map[string]int{
			"list": e.send(c, http.MethodGet, adminSwitchesPath(restA), nil).Code,
			"set":  e.send(c, http.MethodPut, adminSwitchesPath(restA)+"/staff.prices", body).Code,
		} {
			// The Photographer does not see restaurants at all.
			want := http.StatusForbidden
			if role == "photographer" {
				want = http.StatusNotFound
			}
			if rec != want {
				t.Errorf("%s %s: %d, want %d", role, name, rec, want)
			}
		}
	}
	platform := e.internalUser("platform_owner")
	expect(t, "platform owner set", e.send(platform, http.MethodPut, adminSwitchesPath(restA)+"/staff.prices", body), http.StatusOK, "")
	if e.switches(platform, adminSwitchesPath(restA))["staff.prices"].IsOn {
		t.Error("the switch is still on")
	}
}

func TestRoleSwitchIsolation(t *testing.T) {
	e := newMemberEnv(t)
	_, _, ownerA := e.restaurantUser(restA, "owner")
	_, _, ownerB := e.restaurantUser(restB, "owner")
	expect(t, "list other", e.send(ownerA, http.MethodGet, switchesPath(restB), nil), http.StatusNotFound, "not_found")
	expect(t, "set other", e.send(ownerA, http.MethodPut, switchesPath(restB)+"/staff.prices",
		map[string]any{"is_on": false, "from": true}), http.StatusNotFound, "not_found")
	e.setSwitch(ownerA, restA, "staff.prices", false)
	if !e.switches(ownerB, switchesPath(restB))["staff.prices"].IsOn {
		t.Error("another restaurant's switch changed")
	}
}
