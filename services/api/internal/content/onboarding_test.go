package content_test

// The onboarding approval of the whole menu (D-143, D-116): the team sends,
// the Owner or a Manager approves everything at once or asks for changes.

import (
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
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// obFx is restaurant A with signed-in people: the menu starts with no dish.
type obFx struct {
	*hx
	owner, manager, staff, admin, support *hxClient
}

func obFrom(x *hx) *obFx {
	return &obFx{hx: x, owner: x.restaurantClient(x.owner), manager: x.restaurantClient(x.manager),
		staff: x.restaurantClient(x.other), admin: x.adminClient(x.admin), support: x.adminClient(x.support)}
}

func newOb(t *testing.T) *obFx { return obFrom(newHx(t)) }

func (o *obFx) app(tail string) string   { return hxApp(o.a, tail) }
func (o *obFx) adm(tail string) string   { return "/api/admin/restaurants/" + o.a.String() + tail }
func (o *obFx) obApp(tail string) string { return o.app("/onboarding-approvals" + tail) }
func (o *obFx) obAdm(tail string) string { return o.adm("/onboarding-approvals" + tail) }

func obBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode %q: %v", rec.Body.String(), err)
	}
	return out
}

func (o *obFx) ok(c *hxClient, method, path string, body any, status int) map[string]any {
	o.t.Helper()
	rec := o.send(c, method, path, body)
	if rec.Code != status {
		o.t.Fatalf("%s %s: %d %s, want %d", method, path, rec.Code, rec.Body.String(), status)
	}
	if status == http.StatusNoContent {
		return nil
	}
	return obBody(o.t, rec)
}

func obContent(name string) map[string]any {
	return map[string]any{"name_en": name}
}

// dietContent has diet and allergen details to confirm.
func dietContent(name string) map[string]any {
	return map[string]any{"name_en": name, "dietary_class": "veg", "allergen_state": "contains", "allergen_codes": []string{"milk"}}
}

// dish creates a dish as c: the team's is a draft, the restaurant's approved.
func (o *obFx) dish(c *hxClient, content map[string]any) uuid.UUID {
	o.t.Helper()
	path := o.app("/items")
	if c.user == o.apFx.admin {
		path = o.adm("/items")
	}
	body := o.ok(c, http.MethodPost, path, map[string]any{"category_id": o.catOf[o.a], "price_mode": "listed",
		"content": content, "prices": []map[string]any{{"amount_paise": 9000}}}, http.StatusCreated)
	return uuid.MustParse(body["id"].(string))
}

// teamSave saves content over the dish's current version as the team.
func (o *obFx) teamSave(item uuid.UUID, content map[string]any) *httptest.ResponseRecorder {
	o.t.Helper()
	return o.saveAs(o.admin, o.adm("/items/"+item.String()+"/revisions"), item, content)
}

func (o *obFx) ownerSave(item uuid.UUID, content map[string]any) {
	o.t.Helper()
	rec := o.saveAs(o.owner, o.app("/items/"+item.String()+"/revisions"), item, content)
	hxExpect(o.t, "owner save", rec, http.StatusOK, "")
}

func (o *obFx) saveAs(c *hxClient, path string, item uuid.UUID, content map[string]any) *httptest.ResponseRecorder {
	o.t.Helper()
	return o.send(c, http.MethodPost, path, o.saveBody(item, content))
}

// saveBody reads the open version on the fixture's own connection, so a test
// that saves from a goroutine calls it first.
func (o *obFx) saveBody(item uuid.UUID, content map[string]any) map[string]any {
	o.t.Helper()
	body := map[string]any{"content": content}
	var id uuid.UUID
	var version int32
	err := o.d.Admin.QueryRow(context.Background(), `SELECT id, version FROM menu_item_revisions
		WHERE item_id = $1 AND state IN ('draft','awaiting_approval','changes_requested')`, item).Scan(&id, &version)
	if err == nil {
		body["draft_id"], body["version"] = id, version
		return body
	}
	var approved *uuid.UUID
	_ = o.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&approved)
	body["approved_id"] = approved
	return body
}

func (o *obFx) menu(c *hxClient) map[string]any {
	o.t.Helper()
	path := o.app("/menu")
	if c.user == o.apFx.admin {
		path = o.adm("/menu")
	}
	return o.ok(c, http.MethodGet, path, nil, http.StatusOK)
}

// sendMenu sends the onboarding approval and returns its answer.
func (o *obFx) sendMenu() map[string]any {
	o.t.Helper()
	return o.ok(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}, http.StatusCreated)
}

func (o *obFx) current(c *hxClient) map[string]any {
	o.t.Helper()
	return o.ok(c, http.MethodGet, o.obApp("/current"), nil, http.StatusOK)
}

// dishes are the dishes of a current approval, in order.
func dishesOf(cur map[string]any) []map[string]any {
	var out []map[string]any
	for _, c := range cur["categories"].([]any) {
		for _, d := range c.(map[string]any)["dishes"].([]any) {
			out = append(out, d.(map[string]any))
		}
	}
	return out
}

func dishOf(t *testing.T, cur map[string]any, item uuid.UUID) map[string]any {
	t.Helper()
	for _, d := range dishesOf(cur) {
		if d["id"] == item.String() {
			return d
		}
	}
	t.Fatalf("dish %s is not in the approval", item)
	return nil
}

func (o *obFx) approveAs(c *hxClient, cur map[string]any, ticks ...uuid.UUID) *httptest.ResponseRecorder {
	o.t.Helper()
	dietary := []map[string]any{}
	for _, item := range ticks {
		r := dishOf(o.t, cur, item)["revision"].(map[string]any)
		dietary = append(dietary, map[string]any{"revision_id": r["revision_id"], "content_sha256": r["content_sha256"]})
	}
	return o.send(c, http.MethodPost, o.obApp("/"+cur["id"].(string)+"/approve"),
		map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": dietary})
}

func (o *obFx) approveNow(c *hxClient, ticks ...uuid.UUID) {
	o.t.Helper()
	hxExpect(o.t, "approve", o.approveAs(c, o.current(c), ticks...), http.StatusNoContent, "")
}

func (o *obFx) sendBack(c *hxClient, id string, comments ...map[string]any) *httptest.ResponseRecorder {
	o.t.Helper()
	if comments == nil {
		comments = []map[string]any{}
	}
	return o.send(c, http.MethodPost, o.obApp("/"+id+"/request-changes"), map[string]any{"comments": comments})
}

func (o *obFx) versions(item uuid.UUID) []string {
	o.t.Helper()
	rows, err := o.d.Admin.Query(context.Background(), `SELECT state FROM menu_item_revisions WHERE item_id = $1 ORDER BY revision_no`, item)
	if err != nil {
		o.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		o.t.Fatal(err)
	}
	return out
}

func (o *obFx) text(sql string, args ...any) string {
	o.t.Helper()
	var s string
	if err := o.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		o.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// translate writes, as the team, a translation of s and, with check, checks it.
func (o *obFx) translate(locale string, s translation.Subject, name string, check bool) uuid.UUID {
	o.t.Helper()
	var out translation.Translation
	err := o.as(o.apFx.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		_, hash, _, err := translation.Source(ctx, tx, o.a, s, false)
		if err != nil {
			return err
		}
		out, err = translation.Save(ctx, tx, o.a, teamchange.Actor{UserID: o.apFx.admin, Internal: true, HoldsDraft: true}, translation.SaveInput{Locale: locale, Subject: s, SourceSHA256: hash,
			Text: translation.Text{Name: name}}, time.Now())
		if err != nil || !check {
			return err
		}
		return translation.Check(ctx, tx, o.a, teamchange.Actor{UserID: o.apFx.admin, Internal: true, HoldsDraft: true}, locale, []translation.Seen{{ID: out.ID, SHA256: out.ContentSHA256}}, time.Now())
	})
	if err != nil {
		o.t.Fatalf("translate %s %+v: %v", locale, s, err)
	}
	return out.ID
}

func (o *obFx) trState(id uuid.UUID) string {
	o.t.Helper()
	return o.text(`SELECT state FROM translations WHERE id = $1`, id)
}

func (o *obFx) languages(codes string) {
	o.t.Helper()
	o.exec(`UPDATE restaurants SET enabled_locales = $2 WHERE id = $1`, o.a, codes)
}

func categorySubject(id uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectCategory, ID: id}
}

func TestSendTakesWholeMenu(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn,hi}")
	fresh := o.dish(o.admin, obContent("Idli"))
	edited := o.dish(o.owner, obContent("Vada"))
	hxExpect(t, "team edit", o.teamSave(edited, obContent("Medu Vada")), http.StatusOK, "")
	kept := o.dish(o.owner, obContent("Masala Dosa"))
	hidden := o.dish(o.admin, obContent("Upma"))
	o.exec(`UPDATE menu_items SET visibility = 'hidden' WHERE id = $1`, hidden)
	archived := o.dish(o.admin, obContent("Poha"))
	o.ok(o.admin, http.MethodPost, o.adm("/items/"+archived.String()+"/archive"), map[string]any{"version": 1}, http.StatusNoContent)

	categoryKN := o.translate("kn", categorySubject(o.catOf[o.a]), trText["kn"], true)
	dishKN := o.translate("kn", itemSubject(kept), trText["kn"], true)
	notPicked := o.translate("hi", itemSubject(kept), trText["hi"], true)
	o.languages("{en,kn}") // a language switched off keeps its translations

	sent := o.sendMenu()
	if sent["kind"] != "onboarding" || sent["state"] != "sent_to_owner" || sent["unchecked_translations"] != float64(0) {
		t.Errorf("send answered %v", sent)
	}
	cur := o.current(o.owner)
	var ids []string
	for _, d := range dishesOf(cur) {
		ids = append(ids, d["id"].(string))
	}
	for _, want := range []uuid.UUID{fresh, edited, kept, hidden} {
		if !slices.Contains(ids, want.String()) {
			t.Errorf("dish %s is missing from %v", want, ids)
		}
	}
	if len(ids) != 4 {
		t.Errorf("%d dishes, want 4 (the archived one is left out)", len(ids))
	}
	if got := dishOf(t, cur, edited)["revision"].(map[string]any)["content"].(map[string]any)["name_en"]; got != "Medu Vada" {
		t.Errorf("the edited dish shows %v", got)
	}
	for item, want := range map[uuid.UUID][]string{fresh: {"awaiting_approval"}, edited: {"approved", "awaiting_approval"},
		kept: {"approved"}, hidden: {"awaiting_approval"}} {
		if got := o.versions(item); !slices.Equal(got, want) {
			t.Errorf("versions of %s: %v, want %v", item, got, want)
		}
	}
	if o.trState(categoryKN) != "awaiting_approval" || o.trState(dishKN) != "awaiting_approval" || o.trState(notPicked) != "checked" {
		t.Errorf("translations %s, %s, %s", o.trState(categoryKN), o.trState(dishKN), o.trState(notPicked))
	}
	if n := len(dishOf(t, cur, kept)["translations"].([]any)); n != 1 {
		t.Errorf("%d translations of the kept dish, want the Kannada one", n)
	}
	if got, want := cur["languages"], []any{"en", "kn"}; fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("languages %v", got)
	}
	if o.menu(o.owner)["onboarding"] != "waiting" {
		t.Errorf("menu says %v", o.menu(o.owner)["onboarding"])
	}
}

func TestSendCountsLeftOutTranslations(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	kept := o.dish(o.owner, obContent("Masala Dosa"))
	draft := o.translate("kn", itemSubject(kept), trText["kn"], false)
	if got := o.sendMenu()["unchecked_translations"]; got != float64(1) {
		t.Errorf("unchecked_translations %v, want 1", got)
	}
	if o.trState(draft) != "draft" {
		t.Errorf("the unchecked translation is %s", o.trState(draft))
	}
}

func TestAssigneeAndQueue(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	o.exec(`UPDATE restaurants SET assigned_to = $2 WHERE id = $1`, o.a, o.apFx.admin)
	sent := o.sendMenu()
	if sent["assigned_to"] != o.apFx.admin.String() {
		t.Errorf("assigned to %v, want the restaurant's assignee", sent["assigned_to"])
	}
	queue := func(c *hxClient) []any {
		return o.ok(c, http.MethodGet, "/api/admin/review-requests?assignee=me", nil, http.StatusOK)["review_requests"].([]any)
	}
	if q := queue(o.admin); len(q) != 1 || q[0].(map[string]any)["kind"] != "onboarding" {
		t.Errorf("queue %v", q)
	}
	id := sent["id"].(string)
	path := o.obAdm("/" + id + "/assignee")
	rec := o.send(o.admin, http.MethodPut, path, map[string]any{"assigned_to": o.apFx.owner, "version": sent["version"]})
	hxExpect(t, "a restaurant user", rec, http.StatusUnprocessableEntity, "validation")
	got := o.ok(o.admin, http.MethodPut, path, map[string]any{"assigned_to": o.adminB, "version": sent["version"]}, http.StatusOK)
	if got["assigned_to"] != o.adminB.String() {
		t.Errorf("assignee %v", got["assigned_to"])
	}
	hxExpect(t, "stale version", o.send(o.admin, http.MethodPut, path, map[string]any{"assigned_to": nil, "version": sent["version"]}),
		http.StatusConflict, "version_conflict")
	if len(queue(o.admin)) != 0 || len(queue(o.adminClient(o.adminB))) != 1 {
		t.Error("the queue did not follow the new assignee")
	}
}

func TestSendRefusals(t *testing.T) {
	o := newOb(t)
	hxExpect(t, "empty menu", o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}), http.StatusConflict, "menu_empty")

	item := o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	cur := o.current(o.owner)
	target := dishOf(t, cur, item)["revision"].(map[string]any)["target_id"]
	hxExpect(t, "send back", o.sendBack(o.owner, cur["id"].(string), map[string]any{"target_id": target, "comment": "Wrong name"}),
		http.StatusNoContent, "")
	hxExpect(t, "a comment unanswered", o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}), http.StatusConflict, "changes_open")

	o.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, o.a, o.apFx.owner)
	hxExpect(t, "after onboarding", o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{}), http.StatusConflict, "onboarding_ended")
}

// seedApproved adds n dishes that the restaurant approved, each with checked
// translations of its name in three languages, straight into the database.
func (o *obFx) seedApproved(n int) []uuid.UUID {
	o.t.Helper()
	src := translation.SourceHash(translation.Text{Name: "Masala Dosa"})
	items := make([]uuid.UUID, n)
	for i := range items {
		item, revs := o.item(o.a, 0, "approved")
		items[i] = item
		o.exec(`UPDATE menu_items SET sort_order = $2 WHERE id = $1`, item, i+1)
		for _, locale := range []string{"kn", "hi", "ta"} {
			text := translation.Text{Name: trText[locale]}
			sum := translation.ContentHash(locale, translation.SubjectItem, src, text)
			o.exec(`INSERT INTO translations (id, restaurant_id, locale, subject_type, item_id, source_revision_id, source_sha256, name, origin,
				content_sha256, state, editors, checked_by, checked_at, created_by)
				VALUES ($1, $2, $3, 'item', $4, $5, $6, $7, 'human', $8, 'checked', ARRAY[$9::uuid], $9, now(), $9)`,
				uuid.New(), o.a, locale, item, revs[0], src[:], text.Name, sum[:], o.apFx.admin)
		}
	}
	return items
}

func TestSendMoreThan300(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn,hi,ta}")
	o.seedApproved(400)
	start := time.Now()
	o.sendMenu()
	t.Logf("sent 400 dishes and 1200 translations in %s", time.Since(start))
	cur := o.current(o.owner)
	if n := len(dishesOf(cur)); n != 400 {
		t.Fatalf("%d dishes", n)
	}
	start = time.Now()
	hxExpect(t, "approve", o.approveAs(o.owner, cur), http.StatusNoContent, "")
	t.Logf("approved in %s", time.Since(start))
	if n := o.n(`SELECT count(*) FROM translations WHERE restaurant_id = $1 AND state = 'approved'`, o.a); n != 1200 {
		t.Errorf("%d translations approved", n)
	}
}

func TestApproveAfterMenuChangeConflicts(t *testing.T) {
	for name, change := range map[string]func(o *obFx, first, second uuid.UUID){
		"price": func(o *obFx, first, _ uuid.UUID) {
			o.ok(o.staff, http.MethodPut, o.app("/items/"+first.String()+"/prices"),
				map[string]any{"price_mode": "listed", "version": 1, "prices": []map[string]any{{"amount_paise": 12000}}}, http.StatusOK)
		},
		"category name": func(o *obFx, _, _ uuid.UUID) {
			o.ok(o.owner, http.MethodPatch, o.app("/categories/"+o.catOf[o.a].String()), map[string]any{"name": "Tiffin", "version": 1}, http.StatusOK)
		},
		"the Owner's Save": func(o *obFx, first, _ uuid.UUID) { o.ownerSave(first, obContent("Rava Idli")) },
		"order": func(o *obFx, first, second uuid.UUID) {
			o.ok(o.owner, http.MethodPut, o.app("/categories/"+o.catOf[o.a].String()+"/items/order"),
				map[string]any{"ids": []uuid.UUID{second, first}}, http.StatusNoContent)
		},
	} {
		t.Run(name, func(t *testing.T) {
			o := newOb(t)
			first := o.dish(o.admin, obContent("Idli"))
			second := o.dish(o.admin, obContent("Vada"))
			o.sendMenu()
			seen := o.current(o.owner)
			change(o, first, second)
			hxExpect(t, "approve what was seen before", o.approveAs(o.owner, seen), http.StatusConflict, "content_changed")
			if o.menu(o.owner)["onboarding"] != "waiting" || o.n(`SELECT count(*) FROM review_targets WHERE decision = 'approved'`) != 0 {
				t.Error("a refused approval approved something")
			}
			o.approveNow(o.owner)
		})
	}
}

// approveInTx runs the approval as the Owner in a transaction that stays open
// until release is closed, and reports when it has everything locked.
func (o *obFx) approveInTx(cur map[string]any) (release func() error) {
	o.t.Helper()
	held, proceed, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	id := uuid.MustParse(cur["id"].(string))
	menu, ok := content.ParseSHA256(cur["menu_sha256"].(string))
	if !ok {
		o.t.Fatal("menu_sha256 is not a hash")
	}
	queue, err := jobs.NewInsertClient(o.d.Pools.Tenant)
	if err != nil {
		o.t.Fatal(err)
	}
	live := &publishing.Service{Pool: o.d.Pools.Tenant, Queue: queue, Now: time.Now}
	go func() {
		ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: o.apFx.owner})
		done <- db.InRestaurantTx(ctx, o.d.Pools.Tenant, db.Scope{RestaurantID: o.a, UserID: o.apFx.owner}, func(tx pgx.Tx) error {
			err := content.ApproveOnboarding(ctx, tx, o.a, id, o.apFx.owner, menu, nil, true, live, time.Now())
			close(held)
			<-proceed
			return err
		})
	}()
	<-held
	return func() error { close(proceed); return <-done }
}

func TestSaveRacesOnboardingApproval(t *testing.T) {
	// The approval holds its locks first: the team's save waits, then needs a request.
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	release := o.approveInTx(o.current(o.owner))
	saved := make(chan *httptest.ResponseRecorder, 1)
	body := o.saveBody(item, obContent("Rava Idli"))
	go func() { saved <- o.send(o.admin, http.MethodPost, o.adm("/items/"+item.String()+"/revisions"), body) }()
	o.waitBlocked("%from restaurants%", nil)
	if err := release(); err != nil {
		t.Fatalf("approve: %v", err)
	}
	hxExpect(t, "save after the approval", <-saved, http.StatusConflict, "change_request_required")

	// The team's save holds the restaurant first: it is refused while the
	// approval is open, and the approval goes through after it.
	o = newOb(t)
	o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	cur := o.current(o.owner)
	locked, proceed, done := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		done <- o.tenant(o.a, func(ctx context.Context, tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, `SELECT 1 FROM restaurants WHERE id = $1 FOR SHARE`, o.a); err != nil {
				return err
			}
			close(locked)
			<-proceed
			return nil
		})
	}()
	<-locked
	approved := make(chan *httptest.ResponseRecorder, 1)
	go func() { approved <- o.approveAs(o.owner, cur) }()
	o.waitBlocked("%from restaurants%", nil)
	close(proceed)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	hxExpect(t, "approval after the save", <-approved, http.StatusNoContent, "")
}

func TestPriceChangeDuringApprove(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	release := o.approveInTx(o.current(o.owner))
	changed := make(chan *httptest.ResponseRecorder, 1)
	go func() {
		changed <- o.send(o.staff, http.MethodPut, o.app("/items/"+item.String()+"/prices"),
			map[string]any{"price_mode": "listed", "version": 1, "prices": []map[string]any{{"amount_paise": 12000}}})
	}()
	o.waitBlocked("%from restaurants%", nil)
	if err := release(); err != nil {
		t.Fatalf("approve: %v", err)
	}
	hxExpect(t, "price change after the approval", <-changed, http.StatusOK, "")
}

func TestOldRoutesRefuseOnboardingRequest(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)
	rev := dishOf(t, cur, item)["revision"].(map[string]any)
	before := o.text(`SELECT concat_ws(',', state, version, pending_count) FROM review_requests WHERE id = $1`, id)
	rec := o.send(o.owner, http.MethodPost, o.app("/review-requests/"+id+"/decisions"), map[string]any{"decisions": []map[string]any{
		{"target_id": rev["target_id"], "decision": "approved", "content_sha256": rev["content_sha256"]}}})
	hxExpect(t, "old decisions", rec, http.StatusConflict, "revision_state")
	hxExpect(t, "old cancel", o.send(o.admin, http.MethodPost, o.adm("/review-requests/"+id+"/cancel"), map[string]any{"version": sent["version"]}),
		http.StatusConflict, "revision_state")
	if got := o.text(`SELECT concat_ws(',', state, version, pending_count) FROM review_requests WHERE id = $1`, id); got != before {
		t.Errorf("request %s, was %s", got, before)
	}
	hxExpect(t, "withdraw a waiting version", o.send(o.admin, http.MethodPost, o.adm("/revisions/"+rev["revision_id"].(string)+"/withdraw"), nil),
		http.StatusConflict, "in_open_review")
	// The restaurant's old list and read show only old requests.
	list := o.ok(o.owner, http.MethodGet, o.app("/review-requests"), nil, http.StatusOK)["review_requests"].([]any)
	if len(list) != 0 {
		t.Errorf("old list shows %v", list)
	}
	hxExpect(t, "old read", o.send(o.owner, http.MethodGet, o.app("/review-requests/"+id), nil), http.StatusNotFound, "not_found")
}

func TestPreviousReleaseCancelReopensTranslations(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.dish(o.admin, obContent("Idli"))
	tr := o.translate("kn", categorySubject(o.catOf[o.a]), trText["kn"], true)
	sent := o.sendMenu()
	err := o.tenant(o.a, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `UPDATE review_requests SET state = 'cancelled', closed_at = now(), version = version + 1 WHERE id = $1`, sent["id"])
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if o.trState(tr) != "checked" {
		t.Errorf("translation is %s", o.trState(tr))
	}
}

func TestApproveEndsOnboarding(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	item := o.dish(o.admin, obContent("Idli"))
	tr := o.translate("kn", categorySubject(o.catOf[o.a]), trText["kn"], true)
	sent := o.sendMenu()
	o.approveNow(o.manager)

	if got := o.text(`SELECT onboarding_approved_by::text FROM restaurants WHERE id = $1`, o.a); got != o.apFx.manager.String() {
		t.Errorf("approved by %s", got)
	}
	if o.menu(o.owner)["onboarding"] != "ended" || o.trState(tr) != "approved" || !slices.Equal(o.versions(item), []string{"approved"}) {
		t.Errorf("menu %v, translation %s, versions %v", o.menu(o.owner)["onboarding"], o.trState(tr), o.versions(item))
	}
	if n := o.n(`SELECT count(*) FROM approvals WHERE restaurant_id = $1 AND approver_user_id = $2
		AND approver_capacity = 'restaurant_approver' AND channel = 'in_app_review'`, o.a, o.apFx.manager); n != 2 {
		t.Errorf("%d approvals, want the dish and the category name", n)
	}
	id := uuid.MustParse(sent["id"].(string))
	if got := o.text(`SELECT concat_ws(' ', state, pending_count, approved_count) FROM review_requests WHERE id = $1`, id); got != "completed 0 2" {
		t.Errorf("request %s", got)
	}
	if e := o.events("onboarding.sent", id); len(e) != 1 || e[0]["revision_count"] != float64(1) || e[0]["translation_count"] != float64(1) {
		t.Errorf("onboarding.sent %v", e)
	}
	if e := o.events("onboarding.approved", id); len(e) != 1 || e[0]["revision_count"] != float64(1) || e[0]["translation_count"] != float64(1) {
		t.Errorf("onboarding.approved %v", e)
	}
	if len(o.events("review_request.closed", id)) != 1 {
		t.Error("the request's closing is not recorded")
	}
	hxExpect(t, "team save", o.teamSave(item, obContent("Rava Idli")), http.StatusConflict, "change_request_required")
	hxExpect(t, "current", o.send(o.owner, http.MethodGet, o.obApp("/current"), nil), http.StatusNotFound, "not_found")
}

func (o *obFx) confirmedVia(item uuid.UUID) string {
	o.t.Helper()
	return o.text(`SELECT coalesce(r.dietary_confirmed_via, 'none') FROM menu_item_revisions r
		JOIN menu_items i ON i.approved_revision_id = r.id WHERE i.id = $1`, item)
}

func TestApproveWithoutTicksLeavesDetailsNeeded(t *testing.T) {
	o := newOb(t)
	ticked := o.dish(o.admin, dietContent("Idli"))
	unticked := o.dish(o.admin, dietContent("Vada"))
	// Confirmed by the Owner's save: it stays confirmed. One the team then
	// edited is a new version, which needs its own tick (invariant 7).
	kept := o.dish(o.owner, dietContent("Upma"))
	edited := o.dish(o.owner, dietContent("Masala Dosa"))
	changed := dietContent("Masala Dosa")
	changed["description_en"] = "Crisp."
	hxExpect(t, "team edit", o.teamSave(edited, changed), http.StatusOK, "")
	o.sendMenu()
	o.approveNow(o.owner, ticked)
	for item, want := range map[uuid.UUID]string{ticked: "app", unticked: "none", kept: "app", edited: "none"} {
		if got := o.confirmedVia(item); got != want {
			t.Errorf("dish %s confirmed via %s, want %s", item, got, want)
		}
	}
}

func TestApproveWhenOwnerSavedEverything(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	o.ownerSave(item, obContent("Rava Idli"))
	if got := o.text(`SELECT concat_ws(' ', state, pending_count) FROM review_requests WHERE id = $1`, sent["id"]); got != "sent_to_owner 0" {
		t.Errorf("request %s: an onboarding approval never completes by itself", got)
	}
	o.approveNow(o.owner)
	if o.menu(o.owner)["onboarding"] != "ended" {
		t.Error("onboarding did not end")
	}
}

func TestTwoApproversOneWins(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	cur := o.current(o.owner)
	got := make(chan int, 2)
	for _, c := range []*hxClient{o.owner, o.manager} {
		go func() { got <- o.approveAs(c, cur).Code }()
	}
	codes := []int{<-got, <-got}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusNoContent, http.StatusConflict}) {
		t.Errorf("answers %v", codes)
	}
}

func TestRequestChangesThenResend(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	wrong := o.dish(o.admin, obContent("Idli"))
	fine := o.dish(o.admin, obContent("Vada"))
	category := o.translate("kn", categorySubject(o.catOf[o.a]), trText["kn"], true)
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)
	target := dishOf(t, cur, wrong)["revision"].(map[string]any)["target_id"]

	hxExpect(t, "no comment", o.sendBack(o.owner, id), http.StatusUnprocessableEntity, "validation")
	hxExpect(t, "unknown target", o.sendBack(o.owner, id, map[string]any{"target_id": uuid.New(), "comment": "x"}),
		http.StatusUnprocessableEntity, "validation")
	hxExpect(t, "empty comment", o.sendBack(o.owner, id, map[string]any{"target_id": target, "comment": " "}),
		http.StatusUnprocessableEntity, "validation")
	hxExpect(t, "send back", o.sendBack(o.owner, id, map[string]any{"target_id": target, "comment": "It is rava idli"}), http.StatusNoContent, "")

	if !slices.Equal(o.versions(wrong), []string{"changes_requested"}) || !slices.Equal(o.versions(fine), []string{"awaiting_approval"}) {
		t.Errorf("versions %v, %v", o.versions(wrong), o.versions(fine))
	}
	if o.trState(category) != "checked" {
		t.Errorf("translation is %s", o.trState(category))
	}
	if got := o.text(`SELECT concat_ws(' ', state, changes_requested_count) FROM review_requests WHERE id = $1`, id); got != "partially_completed 1" {
		t.Errorf("request %s", got)
	}
	if n := o.n(`SELECT count(*) FROM approvals WHERE restaurant_id = $1`, o.a); n != 0 {
		t.Errorf("%d approvals: nothing is approved in part", n)
	}
	if e := o.events("onboarding.changes_requested", uuid.MustParse(id)); len(e) != 1 || e[0]["revision_count"] != float64(1) {
		t.Errorf("onboarding.changes_requested %v", e)
	}
	if len(o.notes.sentBack) != 1 || !slices.Equal(o.notes.sentBack[0].Users, []uuid.UUID{o.apFx.admin}) {
		t.Errorf("sent back notices %+v", o.notes.sentBack)
	}

	hxExpect(t, "correct", o.teamSave(wrong, obContent("Rava Idli")), http.StatusOK, "")
	o.sendMenu()
	o.approveNow(o.owner)
	if !slices.Equal(o.versions(fine), []string{"approved"}) || o.trState(category) != "approved" {
		t.Errorf("versions %v, translation %s", o.versions(fine), o.trState(category))
	}
}

func TestCancelReturnsMenuToTeam(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	item := o.dish(o.admin, obContent("Idli"))
	tr := o.translate("kn", categorySubject(o.catOf[o.a]), trText["kn"], true)
	sent := o.sendMenu()
	hxExpect(t, "save while waiting", o.teamSave(item, obContent("Rava Idli")), http.StatusConflict, "onboarding_approval_open")
	cancel := o.obAdm("/" + sent["id"].(string) + "/cancel")
	hxExpect(t, "stale cancel", o.send(o.admin, http.MethodPost, cancel, map[string]any{"version": 99}), http.StatusConflict, "version_conflict")
	o.ok(o.admin, http.MethodPost, cancel, map[string]any{"version": sent["version"]}, http.StatusNoContent)
	if o.trState(tr) != "checked" || o.menu(o.admin)["onboarding"] != "open" {
		t.Errorf("translation %s, menu %v", o.trState(tr), o.menu(o.admin)["onboarding"])
	}
	hxExpect(t, "save", o.teamSave(item, obContent("Rava Idli")), http.StatusOK, "")
	hxExpect(t, "current", o.send(o.owner, http.MethodGet, o.obApp("/current"), nil), http.StatusNotFound, "not_found")
}

// A request of the previous release, open when this one starts, can still be
// decided dish by dish and does not end onboarding.
func TestOldRequestStillDecidable(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	var rev uuid.UUID
	var sha string
	if err := o.d.Admin.QueryRow(context.Background(), `SELECT id, encode(content_sha256, 'hex') FROM menu_item_revisions WHERE item_id = $1`,
		item).Scan(&rev, &sha); err != nil {
		t.Fatal(err)
	}
	var id uuid.UUID
	err := o.as(o.apFx.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		r, err := content.CreateReview(ctx, tx, o.a, o.apFx.admin, "Old", nil, []uuid.UUID{rev})
		if err != nil {
			return err
		}
		id = r.ID
		_, err = content.SendReview(ctx, tx, o.a, r.ID, r.Version, time.Now())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	detail := o.ok(o.owner, http.MethodGet, o.app("/review-requests/"+id.String()), nil, http.StatusOK)
	target := detail["targets"].([]any)[0].(map[string]any)["target_id"]
	o.ok(o.owner, http.MethodPost, o.app("/review-requests/"+id.String()+"/decisions"), map[string]any{"decisions": []map[string]any{
		{"target_id": target, "decision": "approved", "content_sha256": sha}}}, http.StatusNoContent)
	if !slices.Equal(o.versions(item), []string{"approved"}) || o.menu(o.owner)["onboarding"] != "open" {
		t.Errorf("versions %v, menu %v", o.versions(item), o.menu(o.owner)["onboarding"])
	}
}

func TestOnboardingPermissions(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)
	approve := map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}}
	comments := map[string]any{"comments": []map[string]any{}}

	hxExpect(t, "Staff reads", o.send(o.staff, http.MethodGet, o.obApp("/current"), nil), http.StatusForbidden, "forbidden_capability")
	hxExpect(t, "Staff approves", o.send(o.staff, http.MethodPost, o.obApp("/"+id+"/approve"), approve), http.StatusForbidden, "forbidden_capability")
	hxExpect(t, "Staff sends back", o.send(o.staff, http.MethodPost, o.obApp("/"+id+"/request-changes"), comments),
		http.StatusForbidden, "forbidden_capability")
	// No internal role approves: there is no such admin route, and an admin
	// session is not one of the restaurant app.
	for name, user := range map[string]uuid.UUID{"menuly_admin": o.apFx.admin, "platform_owner": o.platformOwner,
		"support": o.hx.support, "photographer": o.photographer} {
		c := o.adminClient(user)
		for _, path := range []string{o.obAdm("/" + id + "/approve"), o.obAdm("/" + id + "/request-changes")} {
			if rec := o.sendWith(c, http.MethodPost, path, approve, false); rec.Code != http.StatusNotFound && rec.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s on %s: %d", name, path, rec.Code)
			}
		}
		asRestaurant := &hxClient{user: user, app: o.owner.app, raw: c.raw, csrf: c.csrf}
		if rec := o.send(asRestaurant, http.MethodPost, o.obApp("/"+id+"/approve"), approve); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s on the app route: %d %s", name, rec.Code, rec.Body.String())
		}
	}
	// Sending, cancelling and assigning need review.request.send. Support reads
	// every restaurant and is refused; the Photographer does not reach this one.
	for name, who := range map[string]struct {
		c      *hxClient
		status int
		code   string
	}{
		"support":      {o.support, http.StatusForbidden, "forbidden_capability"},
		"photographer": {o.adminClient(o.photographer), http.StatusNotFound, "not_found"},
	} {
		hxExpect(t, name+" sends", o.send(who.c, http.MethodPost, o.obAdm(""), map[string]any{}), who.status, who.code)
		hxExpect(t, name+" cancels", o.send(who.c, http.MethodPost, o.obAdm("/"+id+"/cancel"), map[string]any{"version": 2}),
			who.status, who.code)
		hxExpect(t, name+" assigns", o.send(who.c, http.MethodPut, o.obAdm("/"+id+"/assignee"), map[string]any{"assigned_to": nil, "version": 2}),
			who.status, who.code)
	}
	if got := o.text(`SELECT state FROM review_requests WHERE id = $1`, id); got != "sent_to_owner" {
		t.Errorf("request is %s", got)
	}
}

func TestOnboardingIsolation(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	id := sent["id"].(string)
	cur := o.current(o.owner)
	body := map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}}
	stranger := o.restaurantClient(o.foreign)
	other := hxApp(o.b, "/onboarding-approvals")
	hxExpect(t, "read A", o.send(stranger, http.MethodGet, o.obApp("/current"), nil), http.StatusNotFound, "not_found")
	hxExpect(t, "approve A", o.send(stranger, http.MethodPost, o.obApp("/"+id+"/approve"), body), http.StatusNotFound, "not_found")
	hxExpect(t, "A's approval through B", o.send(stranger, http.MethodPost, other+"/"+id+"/approve", body), http.StatusNotFound, "not_found")
	hxExpect(t, "B has none", o.send(stranger, http.MethodGet, other+"/current", nil), http.StatusNotFound, "not_found")
	admB := "/api/admin/restaurants/" + o.b.String() + "/onboarding-approvals"
	hxExpect(t, "cancel A's through B", o.send(o.admin, http.MethodPost, admB+"/"+id+"/cancel", map[string]any{"version": sent["version"]}),
		http.StatusNotFound, "not_found")
	hxExpect(t, "unknown restaurant", o.send(o.admin, http.MethodPost, "/api/admin/restaurants/"+uuid.NewString()+"/onboarding-approvals", map[string]any{}),
		http.StatusNotFound, "not_found")
	if got := o.text(`SELECT state FROM review_requests WHERE id = $1`, id); got != "sent_to_owner" {
		t.Errorf("request is %s", got)
	}
}

func TestOnboardingEmails(t *testing.T) {
	o := obFrom(newEmailHx(t))
	o.exec(`UPDATE users SET ui_locale = 'kn' WHERE id = $1`, o.apFx.manager)
	item := o.dish(o.admin, obContent("Idli"))
	sent := o.sendMenu()
	users := o.jobUsers("notify.menu_approval_email")
	if len(users) != 2 || users[o.apFx.owner] != 1 || users[o.apFx.manager] != 1 {
		t.Errorf("menu approval emails to %v", users)
	}
	cur := o.current(o.owner)
	target := dishOf(t, cur, item)["revision"].(map[string]any)["target_id"]
	hxExpect(t, "send back", o.sendBack(o.owner, sent["id"].(string), map[string]any{"target_id": target, "comment": "Secret words"}),
		http.StatusNoContent, "")
	if users := o.jobUsers("notify.menu_sent_back_email"); len(users) != 1 || users[o.apFx.admin] != 1 {
		t.Errorf("sent back emails to %v", users)
	}
	// The request is closed, so only the sent back email is still wanted.
	got := o.runEmailJobs()
	if len(got) != 1 || got[0].To != o.emailOf(o.apFx.admin) || strings.Contains(got[0].Text, "Secret") {
		t.Fatalf("emails %+v", got)
	}
	if !strings.Contains(got[0].Text, "/restaurants/"+o.a.String()+"/menu") {
		t.Errorf("no link to the menu in %q", got[0].Text)
	}
}

func TestMenuApprovalEmailInTheReadersLanguage(t *testing.T) {
	o := obFrom(newEmailHx(t))
	o.exec(`UPDATE users SET ui_locale = 'kn' WHERE id = $1`, o.apFx.manager)
	o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	byTo := map[string]string{}
	for _, m := range o.runEmailJobs() {
		byTo[m.To] = m.Subject
		if !strings.Contains(m.Text, "/r/"+o.a.String()+"/menu/approve") || strings.Contains(m.Text, "Idli") {
			t.Errorf("email body %q", m.Text)
		}
	}
	en, kn := byTo[o.emailOf(o.apFx.owner)], byTo[o.emailOf(o.apFx.manager)]
	if en == "" || kn == "" || en == kn || !strings.Contains(kn, "ಮೆನು") {
		t.Errorf("subjects %q and %q", en, kn)
	}
	if n := o.n(`SELECT count(*) FROM audit_logs WHERE event_name = 'email.sent' AND payload->>'template' = 'menu_approval'`); n != 2 {
		t.Errorf("%d email.sent events", n)
	}
}
