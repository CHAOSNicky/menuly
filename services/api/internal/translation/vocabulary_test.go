package translation_test

// The platform vocabulary page (T8a Task 8, D-114). The tests run against
// MENULY_TEST_DATABASE_URL.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

type vocabLabel struct {
	Text     string `json:"text"`
	Approved bool   `json:"approved"`
}

type vocabTerm struct {
	Kind    string                `json:"kind"`
	Code    string                `json:"code"`
	English string                `json:"english"`
	Labels  map[string]vocabLabel `json:"labels"`
}

const vocabPath = "/api/admin/vocabulary"

func (x *lhx) terms() map[string]vocabTerm {
	x.t.Helper()
	rec := x.send(x.as("platform_owner"), http.MethodGet, vocabPath, nil)
	if rec.Code != http.StatusOK {
		x.t.Fatalf("list: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Terms []vocabTerm `json:"terms"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		x.t.Fatal(err)
	}
	m := map[string]vocabTerm{}
	for _, t := range out.Terms {
		m[t.Kind+" "+t.Code] = t
	}
	return m
}

func (x *lhx) approve(locale string, labels ...map[string]any) (int, string) {
	x.t.Helper()
	rec := x.send(x.as("platform_owner"), http.MethodPost, vocabPath+"/"+locale+"/approve", map[string]any{"labels": labels})
	return rec.Code, rec.Body.String()
}

func label(kind, code, seen, text string) map[string]any {
	return map[string]any{"kind": kind, "code": code, "seen": seen, "label": text}
}

func (x *lhx) events() int {
	x.t.Helper()
	var n int
	if err := x.d.Admin.QueryRow(x.t.Context(), `SELECT count(*) FROM audit_logs WHERE event_name = 'vocabulary.label_approved'`).Scan(&n); err != nil {
		x.t.Fatal(err)
	}
	return n
}

func TestApproveVocabulary(t *testing.T) {
	x := newLhx(t)
	terms := x.terms()
	milk := terms["allergen milk"]
	if milk.English == "" || milk.Labels["kn"] != (vocabLabel{Text: "ಹಾಲು"}) || milk.Labels["hi"].Text != "दूध" || len(milk.Labels) != 3 || len(terms) != 29 {
		t.Fatalf("%d terms, milk %+v", len(terms), milk)
	}
	code, body := x.approve("kn", label("allergen", "milk", "ಹಾಲು", "ಹಾಲು"), label("allergen", "fish", "ಮೀನು", "  ಮೀನುಗಳು "))
	if code != http.StatusNoContent {
		t.Fatalf("approve: %d %s", code, body)
	}
	terms = x.terms()
	if got := terms["allergen milk"].Labels["kn"]; got != (vocabLabel{Text: "ಹಾಲು", Approved: true}) {
		t.Errorf("milk %+v", got)
	}
	if got := terms["allergen fish"].Labels["kn"]; got != (vocabLabel{Text: "ಮೀನುಗಳು", Approved: true}) {
		t.Errorf("fish %+v", got)
	}
	if terms["allergen milk"].Labels["hi"].Approved || terms["allergen eggs"].Labels["kn"].Approved {
		t.Error("another label was approved")
	}
	var changed, same int
	if err := x.d.Admin.QueryRow(t.Context(), `SELECT count(*) FILTER (WHERE payload->>'text_changed' = 'true'), count(*) FILTER (WHERE payload->>'text_changed' = 'false')
		FROM audit_logs WHERE event_name = 'vocabulary.label_approved' AND restaurant_id IS NULL AND actor_user_id = $1`, x.users["platform_owner"]).Scan(&changed, &same); err != nil {
		t.Fatal(err)
	}
	if changed != 1 || same != 1 {
		t.Errorf("events: %d changed, %d unchanged", changed, same)
	}
}

func TestApproveVocabularyStaleConflicts(t *testing.T) {
	x := newLhx(t)
	code, body := x.approve("kn", label("allergen", "milk", "ಹಾಲು", "ಹಾಲು"), label("allergen", "fish", "older", "ಮೀನು"))
	if code != http.StatusConflict || !containsCode(body, "content_changed") {
		t.Fatalf("%d %s", code, body)
	}
	if x.terms()["allergen milk"].Labels["kn"].Approved || x.events() != 0 {
		t.Error("a part of the batch was written")
	}
}

func TestApproveVocabularyWrongScript(t *testing.T) {
	x := newLhx(t)
	defer func() {
		if t.Failed() {
			t.Log(x.logs.String())
		}
	}()
	long := ""
	for range 61 {
		long += "ಕ"
	}
	for name, c := range map[string]struct {
		text, field, code string
	}{
		"Hindi in Kannada": {"दूध", "labels[1].label", "wrong_script"},
		"empty":            {"   ", "labels[1].label", "label_required"},
		"too long":         {long, "labels[1].label", "text_too_long"},
		"a control":        {"ಮೀನು\u0007", "labels[1].label", "text_invalid"},
	} {
		status, body := x.approve("kn", label("allergen", "milk", "ಹಾಲು", "ಹಾಲು"), label("allergen", "fish", "ಮೀನು", c.text))
		if status != http.StatusUnprocessableEntity || !containsField(body, c.field, c.code) {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
	for name, c := range map[string]struct {
		labels      []map[string]any
		field, code string
	}{
		"no labels":    {nil, "labels", "labels_required"},
		"unknown term": {[]map[string]any{label("allergen", "stone", "x", "ಮೀನು")}, "labels[0]", "unknown_term"},
		"twice":        {[]map[string]any{label("allergen", "milk", "ಹಾಲು", "ಹಾಲು"), label("allergen", "milk", "ಹಾಲು", "ಹಾಲು")}, "labels[1]", "duplicate"},
	} {
		status, body := x.approve("kn", c.labels...)
		if status != http.StatusUnprocessableEntity || !containsField(body, c.field, c.code) {
			t.Errorf("%s: %d %s", name, status, body)
		}
	}
	for _, locale := range []string{"en", "fr"} {
		if status, body := x.approve(locale, label("allergen", "milk", "Milk", "Milk")); status != http.StatusNotFound {
			t.Errorf("%s: %d %s", locale, status, body)
		}
	}
	if x.events() != 0 {
		t.Error("a refused batch was written")
	}
}

func TestVocabularyTxSeesNoRestaurant(t *testing.T) {
	x := newLhx(t)
	x.categoryTr(x.a, "draft")
	err := db.InVocabularyTx(t.Context(), x.d.Pools.Tenant, x.users["platform_owner"], func(tx pgx.Tx) error {
		for _, table := range []string{"restaurants", "menu_categories", "translations", "restaurant_language_approvers", "restaurant_memberships"} {
			var n int
			if err := tx.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
				return err
			}
			if n != 0 {
				t.Errorf("%s: %d rows seen", table, n)
			}
		}
		var write string
		if err := tx.QueryRow(context.Background(), `SELECT current_setting('app.vocabulary_write')`).Scan(&write); err != nil {
			return err
		}
		if write != "on" {
			t.Errorf("app.vocabulary_write = %q", write)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.InVocabularyTx(t.Context(), x.d.Pools.Tenant, uuid.Nil, func(pgx.Tx) error { return nil }); err == nil {
		t.Error("a transaction without a user ran")
	}
}

func TestVocabularyPermission(t *testing.T) {
	x := newLhx(t)
	body := map[string]any{"labels": []any{label("allergen", "milk", "ಹಾಲು", "ಹಾಲು")}}
	for _, role := range []string{"menuly_admin", "support", "photographer"} {
		c := x.as(role)
		for _, rec := range []int{
			x.send(c, http.MethodGet, vocabPath, nil).Code,
			x.send(c, http.MethodPost, vocabPath+"/kn/approve", body).Code,
		} {
			if rec != http.StatusForbidden {
				t.Errorf("%s: %d", role, rec)
			}
		}
	}
	for _, role := range []string{"owner", "manager", "staff"} {
		// The restaurant host does not serve the path, so it is not in the contract there.
		c := x.as(role)
		req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, vocabPath, nil)
		req.Host = "app.menuly.co.in"
		req.Header.Set("Cookie", identity.CookieName(c.app)+"="+c.raw)
		rec := httptest.NewRecorder()
		x.h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s: %d, the restaurant host has no such route", role, rec.Code)
		}
	}
	if x.events() != 0 {
		t.Error("a refused approval was written")
	}
}

func problemOf(body string) (code string, fields map[string]string) {
	var p struct {
		Code   string            `json:"code"`
		Errors map[string]string `json:"errors"`
	}
	_ = json.Unmarshal([]byte(body), &p)
	return p.Code, p.Errors
}

func containsCode(body, code string) bool {
	got, _ := problemOf(body)
	return got == code
}

func containsField(body, field, code string) bool {
	_, fields := problemOf(body)
	return fields[field] == code
}
