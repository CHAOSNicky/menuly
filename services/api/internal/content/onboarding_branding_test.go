package content_test

// Branding in the onboarding approval, and its translations (D-116, D-143,
// D-192): the team sends it with the menu, the Owner or a Manager approves it or
// comments on it, and its words are translated as the restaurant's own.

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

// picture records a checked upload of the restaurant for purpose.
func (o *obFx) picture(purpose string) uuid.UUID {
	o.t.Helper()
	id := uuid.New()
	o.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, sha256, validation_state, uploaded_by)
		VALUES ($1, $2, $3, 'menuly-test', $4, $5, 'valid', $6)`,
		id, o.a, purpose, "media/originals/"+id.String(), append(id[:], id[:]...), o.apFx.admin)
	return id
}

// brand saves the branding as c over replaces and returns the version.
func (o *obFx) brand(c *hxClient, replaces any, with map[string]any) map[string]any {
	o.t.Helper()
	path := o.app("/branding")
	if c.user == o.apFx.admin {
		path = o.adm("/branding")
	}
	body := map[string]any{"display_name": "E2E Cafe", "slogan": "Fresh every day", "description": "Food from our kitchen",
		"template": "ember", "main_colour": "", "accent_colour": "", "effects": true, "logo": nil, "cover": nil,
		"google_rating": "", "google_reviews": 0, "replaces": replaces, "confirmed": true}
	for k, v := range with {
		body[k] = v
	}
	return o.ok(c, http.MethodPut, path, body, http.StatusOK)
}

func restaurantSubject(rid uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectRestaurant, ID: rid}
}

// translateRestaurant writes, as the team, the restaurant's words in Kannada
// and, with check, checks them.
func (o *obFx) translateRestaurant(check bool) uuid.UUID {
	o.t.Helper()
	actor := teamchange.Actor{UserID: o.apFx.admin, Internal: true, HoldsDraft: true}
	var out translation.Translation
	err := o.as(o.apFx.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		s := restaurantSubject(o.a)
		english, hash, _, err := translation.Source(ctx, tx, o.a, s, false)
		if err != nil {
			return err
		}
		text := translation.Text{Name: "ಇಟುಇ ಕೆಫೆ"}
		if english.Description != "" {
			text.Description = "ಊಟ"
		}
		if english.Portion != "" {
			text.Portion = "ತಾಜಾ"
		}
		out, err = translation.Save(ctx, tx, o.a, actor, translation.SaveInput{Locale: "kn", Subject: s, SourceSHA256: hash, Text: text}, time.Now())
		if err != nil || !check {
			return err
		}
		return translation.Check(ctx, tx, o.a, actor, "kn", []translation.Seen{{ID: out.ID, SHA256: out.ContentSHA256}}, time.Now())
	})
	if err != nil {
		o.t.Fatalf("translate the restaurant: %v", err)
	}
	return out.ID
}

func brandingOf(t *testing.T, cur map[string]any) map[string]any {
	t.Helper()
	b, ok := cur["branding"].(map[string]any)
	if !ok {
		t.Fatalf("the approval has no branding: %v", cur["branding"])
	}
	return b
}

// approveBranding approves the current approval as c, with the picture tick.
func (o *obFx) approveBranding(c *hxClient, photos bool) (map[string]any, int) {
	o.t.Helper()
	cur := o.current(c)
	rec := o.send(c, http.MethodPost, o.obApp("/"+cur["id"].(string)+"/approve"),
		map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}, "photos_confirmed": photos})
	return cur, rec.Code
}

func TestSendTakesBranding(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.admin, nil, map[string]any{"logo": o.picture("logo")})
	tr := o.translateRestaurant(true)

	sent := o.sendMenu()
	// The dish, the branding and the translation of its words.
	if sent["target_count"] != float64(3) {
		t.Errorf("target_count %v, want 3", sent["target_count"])
	}
	cur := o.current(o.owner)
	b := brandingOf(t, cur)
	if b["revision_id"] != v["id"] || b["target_id"] == nil || b["slogan"] != "Fresh every day" || b["state"] != "waiting" {
		t.Errorf("branding %v", b)
	}
	list := b["translations"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["id"] != tr.String() || list[0].(map[string]any)["target_id"] == nil {
		t.Errorf("translations %v", list)
	}
	if o.trState(tr) != "awaiting_approval" {
		t.Errorf("the translation is %s", o.trState(tr))
	}
	id := uuid.MustParse(cur["id"].(string))
	if e := o.events("onboarding.sent", id); len(e) != 1 || e[0]["branding_count"] != float64(1) {
		t.Errorf("onboarding.sent %v", e)
	}
}

func TestSendShowsApprovedBranding(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.owner, nil, nil)
	sent := o.sendMenu()
	if sent["target_count"] != float64(1) {
		t.Errorf("target_count %v, want the dish only", sent["target_count"])
	}
	b := brandingOf(t, o.current(o.owner))
	if b["revision_id"] != v["id"] || b["target_id"] != nil || b["state"] != "approved" {
		t.Errorf("branding %v", b)
	}
}

func TestApprovalWithoutBranding(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	o.sendMenu()
	cur := o.current(o.owner)
	if b, ok := cur["branding"]; !ok || b != nil {
		t.Errorf("branding %v, want null", b)
	}
}

func TestApproveApprovesBranding(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.admin, nil, map[string]any{"display_name": "Idli House", "logo": o.picture("logo")})
	tr := o.translateRestaurant(true)
	o.sendMenu()

	cur, status := o.approveBranding(o.manager, true)
	if status != http.StatusNoContent {
		t.Fatalf("approve: %d", status)
	}
	id := v["id"].(string)
	if got := o.text(`SELECT state || ' ' || confirmed_via FROM branding_revisions WHERE id = $1`, id); got != "approved onboarding_approval" {
		t.Errorf("version %q", got)
	}
	if got := o.text(`SELECT display_name FROM restaurants WHERE id = $1`, o.a); got != "Idli House" {
		t.Errorf("name %q", got)
	}
	target := brandingOf(t, cur)["target_id"].(string)
	if n := o.n(`SELECT count(*) FROM approvals WHERE target_type = 'branding_revision' AND target_id = $1 AND review_target_id = $2
		AND approver_capacity = 'restaurant_approver' AND channel = 'in_app_review'`, id, target); n != 1 {
		t.Errorf("%d approvals of the branding", n)
	}
	if got := o.trState(tr); got != "approved" {
		t.Errorf("the translation is %s", got)
	}
	request := uuid.MustParse(cur["id"].(string))
	if e := o.events("onboarding.approved", request); len(e) != 1 || e[0]["branding_count"] != float64(1) {
		t.Errorf("onboarding.approved %v", e)
	}
}

func TestApprovalNeedsPictureTick(t *testing.T) {
	for _, field := range []string{"logo", "cover"} {
		t.Run(field, func(t *testing.T) {
			o := newOb(t)
			o.dish(o.admin, obContent("Idli"))
			v := o.brand(o.admin, nil, map[string]any{field: o.picture(field)})
			o.sendMenu()
			cur := o.current(o.owner)
			rec := o.send(o.owner, http.MethodPost, o.obApp("/"+cur["id"].(string)+"/approve"),
				map[string]any{"menu_sha256": cur["menu_sha256"], "dietary": []any{}})
			hxExpect(t, "approve without the tick", rec, http.StatusUnprocessableEntity, "validation")
			if got := o.text(`SELECT state FROM branding_revisions WHERE id = $1`, v["id"]); got != "waiting" {
				t.Errorf("version %q", got)
			}
			if _, status := o.approveBranding(o.owner, true); status != http.StatusNoContent {
				t.Errorf("with the tick: %d", status)
			}
		})
	}
}

// A new version that keeps the approved pictures asks for no tick again.
func TestApprovalOfKeptPictureNeedsNoTick(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	logo := o.picture("logo")
	v := o.brand(o.owner, nil, map[string]any{"logo": logo})
	o.brand(o.admin, v["id"], map[string]any{"logo": logo, "slogan": "Hot and fresh"})
	o.sendMenu()
	if _, status := o.approveBranding(o.owner, false); status != http.StatusNoContent {
		t.Errorf("approve: %d", status)
	}
}

func TestCommentOnBranding(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.admin, nil, nil)
	o.sendMenu()
	cur := o.current(o.owner)
	id, target := cur["id"].(string), brandingOf(t, cur)["target_id"]
	rec := o.sendBack(o.owner, id, map[string]any{"target_id": target, "comment": "The name is wrong"})
	hxExpect(t, "send back", rec, http.StatusNoContent, "")

	if got := o.text(`SELECT state || ' ' || review_comment FROM branding_revisions WHERE id = $1`, v["id"]); got != "changes_requested The name is wrong" {
		t.Errorf("version %q", got)
	}
	if e := o.events("onboarding.changes_requested", uuid.MustParse(id)); len(e) != 1 || e[0]["branding_count"] != float64(1) {
		t.Errorf("onboarding.changes_requested %v", e)
	}
	rec = o.send(o.admin, http.MethodPost, o.obAdm(""), map[string]any{})
	hxExpect(t, "send again", rec, http.StatusConflict, "changes_open")

	o.brand(o.admin, v["id"], map[string]any{"display_name": "E2E Cafe Two"})
	o.sendMenu()
	if _, status := o.approveBranding(o.owner, false); status != http.StatusNoContent {
		t.Errorf("approve: %d", status)
	}
}

// The restaurant's own Save while its menu waits replaces the waiting version:
// the approval shows the new one and stays decidable.
func TestOwnerSaveDuringApproval(t *testing.T) {
	o := newOb(t)
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.admin, nil, nil)
	o.sendMenu()
	old := o.current(o.owner)
	saved := o.brand(o.owner, v["id"], map[string]any{"slogan": "Our own words"})

	cur := o.current(o.owner)
	if b := brandingOf(t, cur); b["revision_id"] != saved["id"] || b["target_id"] != nil {
		t.Errorf("branding %v", b)
	}
	if cur["menu_sha256"] == old["menu_sha256"] {
		t.Error("the menu hash did not change")
	}
	if got := o.text(`SELECT decision FROM review_targets WHERE target_type = 'branding_revision' AND target_id = $1`, v["id"]); got != "replaced" {
		t.Errorf("the old target is %q", got)
	}
	if _, status := o.approveBranding(o.owner, false); status != http.StatusNoContent {
		t.Errorf("approve: %d", status)
	}
}

// A changed slogan makes the translations outdated; a changed colour does not.
func TestBrandingWordsOutdateTranslations(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.dish(o.admin, obContent("Idli"))
	v := o.brand(o.owner, nil, nil)
	tr := o.translateRestaurant(true)
	o.sendMenu()
	o.approveNow(o.owner)
	if got := o.trState(tr); got != "approved" {
		t.Fatalf("after onboarding: %s", got)
	}

	v = o.brand(o.owner, v["id"], map[string]any{"main_colour": "#ff8800"})
	if got := o.trState(tr); got != "approved" {
		t.Errorf("after a colour: %s", got)
	}
	o.brand(o.owner, v["id"], map[string]any{"main_colour": "#ff8800", "slogan": "New words"})
	if got := o.trState(tr); got != "outdated" {
		t.Errorf("after a slogan: %s", got)
	}
}

// The team's draft of new words during onboarding returns a checked translation
// to draft, as for a dish.
func TestTeamBrandingDraftUnchecksTranslation(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	v := o.brand(o.admin, nil, nil)
	tr := o.translateRestaurant(true)
	v = o.brand(o.admin, v["id"], map[string]any{"effects": false})
	if got := o.trState(tr); got != "checked" {
		t.Errorf("after effects: %s", got)
	}
	o.brand(o.admin, v["id"], map[string]any{"description": "Other words"})
	if got := o.trState(tr); got != "draft" {
		t.Errorf("after a description: %s", got)
	}
}

// A request of one language decides the restaurant's words as a text
// translation, never as a price label.
func TestRestaurantTranslationInLanguageRequest(t *testing.T) {
	for _, decision := range []string{"approved", "changes_requested"} {
		t.Run(decision, func(t *testing.T) {
			o := newOb(t)
			o.languages("{en,kn}")
			o.brand(o.owner, nil, nil)
			tr := o.translateRestaurant(true)
			var sent map[uuid.UUID]translation.Sent
			err := o.as(o.apFx.admin, true, func(ctx context.Context, tx pgx.Tx) (err error) {
				sent, err = translation.Send(ctx, tx, o.a, "kn", []uuid.UUID{tr}, t0)
				return err
			})
			if err != nil || sent[tr].TargetType != "text_translation" {
				t.Fatalf("send %v: %v", sent, err)
			}
			err = o.as(o.apFx.owner, false, func(ctx context.Context, tx pgx.Tx) error {
				got, err := translation.Proposals(ctx, tx, o.a, "kn", []uuid.UUID{tr})
				if err != nil {
					return err
				}
				p := got[tr]
				if p.SubjectType != translation.SubjectRestaurant || p.Source.Name != "E2E Cafe" || p.Source.Portion != "Fresh every day" {
					t.Errorf("proposal %+v", p)
				}
				if err := translation.Lock(ctx, tx, o.a, "kn", []uuid.UUID{tr}); err != nil {
					return err
				}
				if decision == "approved" {
					_, err = translation.Approve(ctx, tx, o.a, translation.ApproveInput{ID: tr, SHA256: sent[tr].SHA256, Approver: o.apFx.owner,
						Capacity: "restaurant_approver", Channel: "in_app_review", ApprovedAt: t0}, t0)
					return err
				}
				return translation.RequestChanges(ctx, tx, o.a, tr, sent[tr].SHA256, "No", t0)
			})
			if err != nil {
				t.Fatal(err)
			}
			if got := o.trState(tr); got != decision {
				t.Errorf("state %s", got)
			}
		})
	}
}

func TestOneOpenRestaurantTranslation(t *testing.T) {
	o := newOb(t)
	o.languages("{en,kn}")
	o.brand(o.owner, nil, nil)
	o.translateRestaurant(false)
	_, err := o.d.Admin.Exec(context.Background(), `INSERT INTO translations (id, restaurant_id, locale, subject_type, source_sha256, name,
		origin, content_sha256, created_by) VALUES ($1, $2, 'kn', 'restaurant', $3, 'ಕೆಫೆ', 'human', $3, $4)`,
		uuid.New(), o.a, make([]byte, 32), o.apFx.admin)
	if err == nil {
		t.Fatal("a second open translation of the restaurant was accepted")
	}
}

// The restaurant has nothing to translate until it has branding.
func TestRestaurantSubjectNeedsBranding(t *testing.T) {
	o := newOb(t)
	err := o.as(o.apFx.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		_, _, _, err := translation.Source(ctx, tx, o.a, restaurantSubject(o.a), false)
		return err
	})
	if err == nil {
		t.Fatal("a source without branding")
	}
}
