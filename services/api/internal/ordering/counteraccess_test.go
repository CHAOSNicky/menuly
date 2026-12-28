package ordering_test

import (
	"context"
	"net/http"
	"slices"
	"testing"

	"github.com/google/uuid"
)

// membership is the membership of the client's user at rest.
func (e *env) membership(rest uuid.UUID, c *client) uuid.UUID {
	e.t.Helper()
	var id uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(),
		`SELECT id FROM restaurant_memberships WHERE restaurant_id = $1 AND user_id = $2`, rest, c.user).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// capabilities are what the session endpoint says c may do at rest.
func (e *env) capabilities(rest uuid.UUID, c *client) []string {
	e.t.Helper()
	rec := e.send(c, http.MethodGet, "/api/auth/session", nil)
	expect(e.t, "session", rec, http.StatusOK, "")
	for _, m := range objects(e.t, decode(e.t, rec), "memberships") {
		if m["restaurant_id"] == rest.String() {
			var out []string
			for _, v := range m["capabilities"].([]any) {
				out = append(out, v.(string))
			}
			return out
		}
	}
	return nil
}

func (e *env) counterAccess(owner *client, rest, membership uuid.UUID, from, on bool) int {
	e.t.Helper()
	return e.send(owner, http.MethodPut, appPath(rest, "/counter-access/"+membership.String()),
		map[string]any{"is_on": on, "from": from}).Code
}

func (e *env) staffSwitch(owner *client, rest uuid.UUID, on bool) {
	e.t.Helper()
	rec := e.send(owner, http.MethodPut, appPath(rest, "/role-switches/staff.orders"), map[string]any{"is_on": on, "from": !on})
	expect(e.t, "switch", rec, http.StatusOK, "")
}

func TestSwitchOffStopsStaffWithoutIt(t *testing.T) {
	e := newEnv(t)
	owner, staff := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "staff")
	if got := e.capabilities(restA, staff); !slices.Contains(got, "orders.handle") || slices.Contains(got, "orders.cancel") {
		t.Fatalf("staff before: %v", got)
	}
	e.staffSwitch(owner, restA, false)
	// The next request, without a new login.
	if got := e.capabilities(restA, staff); slices.Contains(got, "orders.handle") {
		t.Fatalf("staff after the switch is off: %v", got)
	}
}

func TestCounterAccessWorksWithSwitchOff(t *testing.T) {
	e := newEnv(t)
	owner, staff := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "staff")
	e.staffSwitch(owner, restA, false)
	mid := e.membership(restA, staff)
	if got := e.counterAccess(owner, restA, mid, false, true); got != http.StatusOK {
		t.Fatalf("give: %d", got)
	}
	got := e.capabilities(restA, staff)
	if !slices.Contains(got, "orders.handle") || !slices.Contains(got, "orders.cancel") {
		t.Fatalf("with Counter access: %v", got)
	}
	if got := e.counterAccess(owner, restA, mid, true, false); got != http.StatusOK {
		t.Fatalf("take: %d", got)
	}
	if got := e.capabilities(restA, staff); slices.Contains(got, "orders.handle") || slices.Contains(got, "orders.cancel") {
		t.Fatalf("after it is taken: %v", got)
	}
	events := e.events("member.counter_access_changed", restA)
	if len(events) != 2 || events[0]["to"] != true || events[1]["to"] != false {
		t.Fatalf("events %v", events)
	}
}

func TestCounterAccessListAndOnlyForStaff(t *testing.T) {
	e := newEnv(t)
	owner, manager := e.restaurantUser(restA, "owner"), e.restaurantUser(restA, "manager")
	staff := e.restaurantUser(restA, "staff")
	mid := e.membership(restA, staff)
	rec := e.send(manager, http.MethodGet, appPath(restA, "/counter-access"), nil)
	expect(t, "list", rec, http.StatusOK, "")
	list := objects(t, decode(t, rec), "members")
	if len(list) != 1 || list[0]["id"] != mid.String() || list[0]["is_on"] != false {
		t.Fatalf("list %v", list)
	}
	// A manager gives it; a stale form is refused; saving what is set records nothing.
	if got := e.counterAccess(manager, restA, mid, false, true); got != http.StatusOK {
		t.Fatalf("give: %d", got)
	}
	expect(t, "stale", e.send(manager, http.MethodPut, appPath(restA, "/counter-access/"+mid.String()),
		map[string]any{"is_on": true, "from": false}), http.StatusConflict, "version_conflict")
	if got := e.counterAccess(manager, restA, mid, true, true); got != http.StatusOK || len(e.events("member.counter_access_changed", restA)) != 1 {
		t.Fatalf("unchanged: %d", got)
	}
	for name, id := range map[string]uuid.UUID{"owner": e.membership(restA, owner), "manager": e.membership(restA, manager)} {
		expect(t, name, e.send(owner, http.MethodPut, appPath(restA, "/counter-access/"+id.String()),
			map[string]any{"is_on": true, "from": false}), http.StatusConflict, "not_staff")
	}
	expect(t, "unknown", e.send(owner, http.MethodPut, appPath(restA, "/counter-access/"+uuid.NewString()),
		map[string]any{"is_on": true, "from": false}), http.StatusNotFound, "not_found")
}

func TestCounterAccessIsLostWithTheRole(t *testing.T) {
	e := newEnv(t)
	owner := e.restaurantUser(restA, "owner")
	flags := func(mid uuid.UUID) int {
		return e.count(`SELECT count(*) FROM restaurant_memberships WHERE id = $1 AND counter_access`, mid)
	}
	staff := e.restaurantUser(restA, "staff")
	mid := e.membership(restA, staff)
	version := func() int { return e.count(`SELECT version FROM restaurant_memberships WHERE id = $1`, mid) }
	role := func(key string) {
		expect(t, "role "+key, e.send(owner, http.MethodPatch, appPath(restA, "/members/"+mid.String()),
			map[string]any{"role": key, "version": version()}), http.StatusOK, "")
	}
	e.counterAccess(owner, restA, mid, false, true)
	role("manager")
	if flags(mid) != 0 {
		t.Fatal("a Staff member made Manager keeps Counter access")
	}
	role("staff")
	if flags(mid) != 0 {
		t.Fatal("back to Staff, the old Counter access returns")
	}
	e.counterAccess(owner, restA, mid, false, true)
	expect(t, "remove", e.send(owner, http.MethodDelete, appPath(restA, "/members/"+mid.String()), nil), http.StatusNoContent, "")
	if flags(mid) != 0 {
		t.Fatal("a removed member keeps Counter access")
	}
	// Invited again: the same row, no flag.
	e.exec(`UPDATE restaurant_memberships SET status = 'active' WHERE id = $1`, mid)
	if flags(mid) != 0 {
		t.Fatal("invited again with Counter access")
	}
}

func TestStaffCannotGiveCounterAccess(t *testing.T) {
	e := newEnv(t)
	staff := e.restaurantUser(restA, "staff")
	mid := e.membership(restA, staff)
	expect(t, "list", e.send(staff, http.MethodGet, appPath(restA, "/counter-access"), nil), http.StatusForbidden, "forbidden_capability")
	expect(t, "give", e.send(staff, http.MethodPut, appPath(restA, "/counter-access/"+mid.String()),
		map[string]any{"is_on": true, "from": false}), http.StatusForbidden, "forbidden_capability")
	other := e.restaurantUser(restB, "owner")
	expect(t, "another restaurant's path", e.send(other, http.MethodGet, appPath(restA, "/counter-access"), nil), http.StatusNotFound, "not_found")
	expect(t, "another restaurant's member", e.send(other, http.MethodPut, appPath(restB, "/counter-access/"+mid.String()),
		map[string]any{"is_on": true, "from": false}), http.StatusNotFound, "not_found")
}

func TestPreviousReleaseReadsCapabilities(t *testing.T) {
	e := newEnv(t)
	staff := e.restaurantUser(restA, "staff")
	var columns string
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT string_agg(column_name, ',' ORDER BY ordinal_position)
		FROM information_schema.columns WHERE table_name = 'member_capabilities'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if columns != "restaurant_id,user_id,role_id,capability" {
		t.Fatalf("view columns %s", columns)
	}
	if got, want := e.count(`SELECT count(*) FROM member_capabilities WHERE user_id = $1`, staff.user),
		e.count(`SELECT count(*) FROM role_capabilities WHERE role_id = $1`, e.roles["staff"]); got != want {
		t.Fatalf("%d capabilities, the role holds %d", got, want)
	}
}
