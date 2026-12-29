package publishing_test

// The team's saves of a restaurant's contact details, which a diner reads and
// orders by, follow the rule of every other team change (D-101 (c), D-144).

import (
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
)

// contactsPath is the profile route, and the body of a save of locality.
func (w *writers) contacts(who *client, base, locality string) (path string, body map[string]any) {
	w.t.Helper()
	got := w.expect(who, http.MethodGet, base+"/profile", nil, http.StatusOK, "")
	return base + "/profile", map[string]any{"city": "Mysuru", "locality": locality, "version": got["version"]}
}

// toldContacts is what the Owner is told of the contact details.
func (a *apiEnv) toldContacts() []string {
	a.t.Helper()
	return a.rows(`SELECT format('%s %s %s %s', subject_type, detail->'fields', change_request_id IS NOT NULL, made_by)
		FROM team_changes WHERE restaurant_id = $1 AND kind = 'contacts' ORDER BY made_at`, restA)
}

func TestTheTeamChangesContactsOnARequest(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	team := *w.admin
	team.request = ""
	path, body := w.contacts(&team, adm(restA, ""), "1st Road")
	w.expect(&team, http.MethodPut, path, body, http.StatusConflict, "change_request_required")
	if got := w.toldContacts(); len(got) != 0 {
		t.Fatalf("told of a refused save: %v", got)
	}

	w.exec(`DELETE FROM river.river_job WHERE kind = 'notify.team_changes_email'`)
	w.expect(w.admin, http.MethodPut, path, body, http.StatusOK, "")
	want := []string{`restaurant ["locality", "city"] t ` + w.admin.user.String()}
	if got := w.toldContacts(); !slices.Equal(got, want) {
		t.Errorf("told %v, want %v", got, want)
	}
	if n := w.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.team_changes_email'`); n != 1 {
		t.Errorf("%d email jobs, want 1", n)
	}
}

func TestContactsNeedNoNoticeFromTheRestaurant(t *testing.T) {
	t.Parallel()
	w := newWriters(t)
	path, body := w.contacts(w.owner, app(restA, ""), "2nd Road")
	w.expect(w.owner, http.MethodPut, path, body, http.StatusOK, "")
	if got := w.toldContacts(); len(got) != 0 {
		t.Errorf("the Owner is told of their own save: %v", got)
	}
}

func TestContactsAreFreeDuringOnboarding(t *testing.T) {
	t.Parallel()
	a := newAPIEnv(t)
	got := a.expect(a.admin, http.MethodGet, adm(restA, "/profile"), nil, http.StatusOK, "")
	saved := a.expect(a.admin, http.MethodPut, adm(restA, "/profile"),
		map[string]any{"city": "Mysuru", "version": got["version"]}, http.StatusOK, "")
	if told := a.toldContacts(); len(told) != 0 {
		t.Errorf("told during onboarding: %v", told)
	}

	// While the menu waits for the restaurant's approval, nothing of the team's
	// changes, as with every other save.
	a.apiDish(a.admin, a.category(restA, "Tiffin", 0), "Idli")
	a.sendForApproval()
	a.expect(a.admin, http.MethodPut, adm(restA, "/profile"),
		map[string]any{"city": "Hassan", "version": saved["version"]}, http.StatusConflict, "onboarding_approval_open")
}

// Every change the team can make on a live menu is refused without the
// restaurant's recorded request, except those of needNoRequest.
func TestTeamWritersNeedARequest(t *testing.T) {
	t.Parallel()
	table := cases()
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !strings.Contains(key, " /api/admin/") || needNoRequest[key] != "" {
			continue
		}
		t.Run(key, func(t *testing.T) {
			w := newWriters(t)
			c := table[key](w)
			team := *c.who
			team.request = ""
			w.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
			w.expect(&team, c.method, c.path, c.body, http.StatusConflict, "change_request_required")
			if jobs := w.renderJobs(restA); len(jobs) != 0 {
				t.Errorf("render jobs %v", jobs)
			}
		})
	}
	for key := range needNoRequest {
		if _, ok := table[key]; !ok {
			t.Errorf("%s: no such case", key)
		}
	}
}

// needNoRequest are the team's routes of cases that need no request, each with
// the reason.
var needNoRequest = map[string]string{
	"POST /api/admin/restaurants/{rid}/dietary-confirmations":            "records the restaurant's own confirmation (D-117)",
	"PUT /api/admin/restaurants/{rid}/categories/{cid}/visibility":       "hides (D-144)",
	"PUT /api/admin/restaurants/{rid}/items/{iid}/visibility":            "hides (D-144)",
	"PUT /api/admin/restaurants/{rid}/menu-settings/unavailable-default": "hides (D-144)",
}
