package content_test

// Tests of the dish details of D-191 against a real database
// (MENULY_TEST_DATABASE_URL; skipped without it).

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
)

func appCode(err error, code string) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && ae.Kind == apperr.Conflict && ae.Code == code
}

func withDetails(name string, more map[string]any) map[string]any {
	out := obContent(name)
	maps.Copy(out, more)
	return out
}

// shownContent is the content of the dish's open version, else its approved one,
// as the team's menu answers it.
func (o *obFx) shownContent(item uuid.UUID) map[string]any {
	o.t.Helper()
	for _, c := range o.menu(o.admin)["categories"].([]any) {
		for _, i := range c.(map[string]any)["items"].([]any) {
			dish := i.(map[string]any)
			if dish["id"] != item.String() {
				continue
			}
			for _, v := range []string{"draft", "approved"} {
				if r, ok := dish[v].(map[string]any); ok {
					return r["content"].(map[string]any)
				}
			}
		}
	}
	o.t.Fatalf("dish %s is not on the menu", item)
	return nil
}

// revisionOf is the dish's latest version.
func (o *obFx) revisionOf(item uuid.UUID) uuid.UUID {
	o.t.Helper()
	return uuid.MustParse(o.text(`SELECT id FROM menu_item_revisions WHERE item_id = $1 ORDER BY revision_no DESC LIMIT 1`, item))
}

func named(list any) []string {
	var out []string
	for _, v := range list.([]any) {
		out = append(out, v.(string))
	}
	return out
}

func TestSaveEachDetail(t *testing.T) {
	o := newOb(t)
	pair := o.dish(o.admin, obContent("Sambar"))
	for name, more := range map[string]map[string]any{
		"cook_minutes":  {"cook_minutes": 20},
		"spice_level":   {"spice_level": 3},
		"serves_min":    {"serves_min": 1, "serves_max": 1},
		"calories_kcal": {"calories_kcal": 350},
		"highlight":     {"highlight": "bestseller"},
		"pairs_with":    {"pairs_with": []any{pair.String()}},
	} {
		created := o.dish(o.admin, withDetails("Idli", more))
		evs := o.events("revision.created", o.revisionOf(created))
		if len(evs) != 1 || !slices.Contains(named(evs[0]["fields_present"]), name) {
			t.Errorf("%s: revision.created %v", name, evs)
		}

		item := o.dish(o.admin, obContent("Vada"))
		hxExpect(t, name, o.teamSave(item, withDetails("Vada", more)), http.StatusOK, "")
		evs = o.events("revision.saved", o.revisionOf(item))
		if len(evs) != 1 || !slices.Contains(named(evs[0]["fields_changed"]), name) {
			t.Errorf("%s: revision.saved %v", name, evs)
		}
		got := o.shownContent(item)
		for field, want := range more {
			if fmt.Sprint(got[field]) != fmt.Sprint(want) {
				t.Errorf("%s: saved %v, read back %v", field, want, got[field])
			}
		}
	}
	// Absent values come back as null, and no pairs as an empty list.
	got := o.shownContent(o.dish(o.admin, obContent("Upma")))
	for _, field := range []string{"cook_minutes", "spice_level", "serves_min", "serves_max", "calories_kcal", "highlight"} {
		if v, ok := got[field]; !ok || v != nil {
			t.Errorf("%s of a dish without details: %v (present %t)", field, v, ok)
		}
	}
	if v, ok := got["pairs_with"].([]any); !ok || len(v) != 0 {
		t.Errorf("pairs_with of a dish without details: %v", got["pairs_with"])
	}
}

func TestPairsAreDishesOfThisMenu(t *testing.T) {
	o := newOb(t)
	sambar := o.dish(o.admin, obContent("Sambar"))
	chutney := o.dish(o.admin, obContent("Chutney"))
	item := o.dish(o.admin, obContent("Idli"))
	foreign, _ := o.item(o.b, 0, "approved")
	for name, id := range map[string]uuid.UUID{"of another restaurant": foreign, "the dish itself": item, "unknown": uuid.New()} {
		rec := o.teamSave(item, withDetails("Idli", map[string]any{"pairs_with": []any{sambar.String(), id.String()}}))
		hxExpect(t, name, rec, http.StatusUnprocessableEntity, "validation")
		if got := hxFieldErrors(t, rec); len(got) != 1 || got["pairs_with[1]"] != "item_unknown" {
			t.Errorf("%s: %v", name, got)
		}
	}
	rec := o.send(o.admin, http.MethodPost, o.adm("/items"), map[string]any{"category_id": o.catOf[o.a], "price_mode": "listed",
		"content": withDetails("Dosa", map[string]any{"pairs_with": []any{foreign.String()}}), "prices": []map[string]any{{"amount_paise": 9000}}})
	hxExpect(t, "a new dish", rec, http.StatusUnprocessableEntity, "validation")

	both := []any{chutney.String(), sambar.String()}
	hxExpect(t, "two pairs", o.teamSave(item, withDetails("Idli", map[string]any{"pairs_with": both})), http.StatusOK, "")
	if got := o.shownContent(item)["pairs_with"]; fmt.Sprint(got) != fmt.Sprint(both) {
		t.Errorf("pairs %v, want %v in this order", got, both)
	}

	// A pair archived later is left out of the menu read and does not stop a
	// Save, whether the form still sends it or not.
	o.ok(o.admin, http.MethodPost, o.adm("/items/"+chutney.String()+"/archive"), map[string]any{"version": 1}, http.StatusNoContent)
	if got := o.shownContent(item)["pairs_with"]; fmt.Sprint(got) != fmt.Sprint([]any{sambar.String()}) {
		t.Errorf("after the archive: pairs %v", got)
	}
	hxExpect(t, "save with the archived pair", o.teamSave(item, withDetails("Idli", map[string]any{"pairs_with": both, "cook_minutes": 10})),
		http.StatusOK, "")
	if n := o.n(`SELECT count(*) FROM menu_item_revision_pairs WHERE revision_id = $1`, o.revisionOf(item)); n != 1 {
		t.Errorf("%d pairs stored after the Save, want 1", n)
	}
}

func TestApprovedDetailsAreFrozen(t *testing.T) {
	o := newOb(t)
	pair := o.dish(o.owner, obContent("Sambar"))
	item := o.dish(o.owner, withDetails("Idli", map[string]any{"cook_minutes": 10, "pairs_with": []any{pair.String()}}))
	rev := o.revisionOf(item)
	for name, c := range map[string]struct{ sql, want string }{
		"a detail": {`UPDATE menu_item_revisions SET cook_minutes = 11 WHERE id = $1`, "revision_content_immutable"},
		"a pair":   {`DELETE FROM menu_item_revision_pairs WHERE revision_id = $1`, "revision_content_immutable"},
	} {
		_, err := o.d.Admin.Exec(context.Background(), c.sql, rev)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s of an approved version: %v, want %s", name, err, c.want)
		}
	}
}

func TestDetailKeepsTranslation(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	item := o.dish(o.owner, obContent("Masala Dosa"))
	kn := o.translate("kn", itemSubject(item), trText["kn"], true)
	o.ownerSave(item, withDetails("Masala Dosa", map[string]any{"spice_level": 2}))
	if got := o.trState(kn); got != "checked" {
		t.Errorf("translation %s after only a detail changed, want checked", got)
	}
}

// foreignHash puts the draft of the dish in the state the release before this
// one leaves it in after a save: the details kept, the hash not covering them.
func (o *obFx) foreignHash(item uuid.UUID) {
	o.t.Helper()
	o.exec(`UPDATE menu_item_revisions SET cook_minutes = 20 WHERE id = $1`, o.revisionOf(item))
}

func TestDraftWithForeignHashIsNotSent(t *testing.T) {
	o := newOb(t)
	item := o.dish(o.admin, obContent("Idli"))
	o.foreignHash(item)
	rec := o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{})
	hxExpect(t, "send", rec, http.StatusConflict, "draft_save_again")

	// The same Save again writes the right hash, and the approval goes through.
	hxExpect(t, "save again", o.teamSave(item, withDetails("Idli", map[string]any{"cook_minutes": 20})), http.StatusOK, "")
	o.sendMenu()
	o.approveNow(o.owner)
	if got := o.versions(item); !slices.Equal(got, []string{"approved"}) {
		t.Errorf("versions %v", got)
	}
}

func TestForeignHashStopsReviewAndApproval(t *testing.T) {
	f := newRvFx(t)
	d := f.target("draft")
	var item uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT item_id FROM menu_item_revisions WHERE id = $1`, d.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	r := f.mustCreate("Dishes", d.ID)
	f.exec(`UPDATE menu_item_revisions SET cook_minutes = 20 WHERE id = $1`, d.ID)
	if _, err := f.send(r, time.Now()); !appCode(err, "draft_save_again") {
		t.Errorf("send: %v, want draft_save_again", err)
	}

	err := f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		if err := lockItem(ctx, tx, item); err != nil {
			return err
		}
		_, err := content.Approve(ctx, tx, f.a, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256,
			Approver: content.Approver{UserID: f.owner}, Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelSaveAndApprove}, time.Now())
		return err
	})
	if !appCode(err, "draft_save_again") {
		t.Errorf("approval: %v, want draft_save_again", err)
	}
}
