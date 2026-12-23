package translation_test

// The team's translations before and after the onboarding approval (D-111,
// D-120, D-144, D-161): which English they translate, which languages they
// work in and when they need the restaurant's recorded request.

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

func teamActor(by uuid.UUID) teamchange.Actor {
	return teamchange.Actor{UserID: by, Internal: true, HoldsDraft: true}
}

func (f *migFx) endOnboarding(rid uuid.UUID) {
	f.t.Helper()
	f.exec(`UPDATE restaurants SET onboarding_approved_at = now(), onboarding_approved_by = $2 WHERE id = $1`, rid, f.owner)
}

func (f *migFx) pick(rid uuid.UUID, locales ...string) {
	f.t.Helper()
	f.exec(`UPDATE restaurants SET enabled_locales = $2 WHERE id = $1`, rid, locales)
}

// onRequest is by with a request of the restaurant that by recorded.
func (f *migFx) onRequest(rid, by uuid.UUID) teamchange.Actor {
	f.t.Helper()
	id := uuid.New()
	f.exec(`INSERT INTO change_requests (id, restaurant_id, asked_by, asked_via, asked_at, note, recorded_by, recorded_at)
		VALUES ($1, $2, 'The Owner', 'phone', $3, 'Asked on the phone.', $4, $3)`, id, rid, now, by)
	a := teamActor(by)
	a.Request = &id
	return a
}

func (f *migFx) saveAs(rid uuid.UUID, a teamchange.Actor, in translation.SaveInput) (translation.Translation, error) {
	var out translation.Translation
	err := f.team(rid, a.UserID, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = translation.Save(ctx, tx, rid, a, in, now)
		return err
	})
	return out, err
}

// teamDraft saves the dish's English as a draft of the team, over the open one.
func (f *migFx) teamDraft(rid, item uuid.UUID, c content.ItemContent) content.Draft {
	f.t.Helper()
	in := catalog.DraftInput{Content: c}
	var id uuid.UUID
	var version int32
	err := f.d.Admin.QueryRow(context.Background(),
		`SELECT id, version FROM menu_item_revisions WHERE item_id = $1 AND state = 'draft'`, item).Scan(&id, &version)
	switch {
	case err == nil:
		in.DraftID, in.Version = &id, version
	case !errors.Is(err, pgx.ErrNoRows):
		f.t.Fatal(err)
	default:
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&in.ApprovedID); err != nil {
			f.t.Fatal(err)
		}
	}
	out, err := f.catalogSvc().SaveItem(context.Background(), rid, item, teamActor(f.staff), in)
	if err != nil {
		f.t.Fatalf("team draft: %v", err)
	}
	if out.State != content.StateDraft {
		f.t.Fatalf("the team's save is %s, not a draft", out.State)
	}
	return out
}

// englishOf is the dish's row on the Kannada sheet, nil when it is not there.
func (f *migFx) englishOf(rid, item uuid.UUID) *translation.Row {
	f.t.Helper()
	for _, r := range f.sheet(rid).Rows {
		if r.SubjectID != nil && *r.SubjectID == item {
			return &r
		}
	}
	return nil
}

func TestTranslateDraftInOnboarding(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	draft := f.teamDraft(f.a, item, content.ItemContent{NameEN: "Ghee Dosa"})

	row := f.englishOf(f.a, item)
	if row == nil || row.Source.Name != "Ghee Dosa" {
		t.Fatalf("the sheet's English is %+v, want the draft's", row)
	}
	saved := f.draft(f.a, f.staff, itemSub(item), nil, dosaKN)
	var revision uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT source_revision_id FROM translations WHERE id = $1`, saved.ID).Scan(&revision); err != nil {
		t.Fatal(err)
	}
	if revision != draft.ID {
		t.Errorf("written for revision %s, want the draft %s", revision, draft.ID)
	}

	// A new dish has no approved English yet; its draft is translated all the same.
	added := uuid.New()
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 2, 'on_request')`, added, f.a, f.cat[f.a])
	f.teamDraft(f.a, added, content.ItemContent{NameEN: "Rava Idli"})
	f.draft(f.a, f.staff, itemSub(added), nil, crispKN)
	if got := f.languages(f.a)[0]; got.Total != 3 || got.Missing != 1 {
		t.Errorf("kn %+v, want 3 subjects with 1 missing", got)
	}
}

func TestOnlyPickedLanguagesInOnboarding(t *testing.T) {
	f := newMigFx(t)
	item := itemSub(f.item[f.a])
	kept := f.draft(f.a, f.staff, categorySub(f.cat[f.a]), nil, mealKN)
	f.pick(f.a, "en", "hi")

	_, err := f.save(f.a, f.staff, f.input(f.a, "kn", item, nil, dosaKN))
	wantCode(t, "a save", err, "language_not_picked")
	wantCode(t, "a check", f.check(f.a, f.staff, seen(kept)), "language_not_picked")
	wantCode(t, "Still correct", f.confirm(f.a, f.staff, []translation.Seen{{ID: kept.ID, SHA256: kept.ContentSHA256}}), "language_not_picked")
	f.wantState("the draft of a language switched off", kept.ID, translation.StateDraft)

	// After onboarding the team works in any language again (D-111).
	f.endOnboarding(f.a)
	if _, err := f.saveAs(f.a, f.onRequest(f.a, f.staff), f.input(f.a, "kn", item, nil, dosaKN)); err != nil {
		t.Errorf("after onboarding: %v", err)
	}
}

func TestDraftEnglishChangeReturnsTranslationToDraft(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	checked := f.checked(f.a, itemSub(item), dosaKN)

	f.teamDraft(f.a, item, content.ItemContent{NameEN: "Ghee Dosa"})

	f.wantState("the checked translation", checked.ID, translation.StateDraft)
	if got := f.events(checked.ID); got[len(got)-1] != "translation.state_changed checked>draft" {
		t.Errorf("events %v", got)
	}
}

func TestDraftEditNeverOutdatesApproved(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	live := f.approvedIn(f.a, "kn", itemSub(item))

	f.teamDraft(f.a, item, content.ItemContent{NameEN: "Ghee Dosa"})

	f.wantState("the approved translation", live.ID, translation.StateApproved)
	if got := f.publishable(f.a); len(got) != 1 || got[0] != live.ID {
		t.Errorf("publishable %v, want the approved one", got)
	}
	// "Still correct" for the draft's English leaves the live one as it is.
	row := f.englishOf(f.a, item)
	err := f.confirm(f.a, f.staff, []translation.Seen{{ID: live.ID, SHA256: live.ContentSHA256, SourceSHA256: row.SourceSHA256}})
	if err != nil {
		t.Fatal(err)
	}
	f.wantState("the approved translation after Still correct", live.ID, translation.StateApproved)
	if _, state, _, _ := f.newest(f.a); state != translation.StateChecked {
		t.Errorf("the copy is %s, want checked", state)
	}
}

func TestAfterOnboardingOnlyApprovedEnglish(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	f.teamDraft(f.a, item, content.ItemContent{NameEN: "Ghee Dosa"})
	ofDraft := f.input(f.a, "kn", itemSub(item), nil, dosaKN)
	added := uuid.New()
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 2, 'on_request')`, added, f.a, f.cat[f.a])
	f.teamDraft(f.a, added, content.ItemContent{NameEN: "Rava Idli"})
	f.endOnboarding(f.a)

	if row := f.englishOf(f.a, item); row == nil || row.Source.Name != "Masala Dosa" {
		t.Errorf("the English is %+v, want the approved one", row)
	}
	if got := f.sheet(f.a).WaitingForEnglish; got != 1 {
		t.Errorf("waiting for English: %d, want 1", got)
	}
	_, err := f.saveAs(f.a, f.onRequest(f.a, f.staff), ofDraft)
	wantCode(t, "a save for the draft's English", err, "source_changed")
}

func TestTranslationSaveAfterOnboarding(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	f.newEnglish(f.a, item, "Masala Dosa", "Crisp", nil, "")
	f.endOnboarding(f.a)
	in := f.input(f.a, "kn", itemSub(item), nil, translation.Text{Name: dosaKN.Name, Description: "ಗರಿಗರಿ"})

	_, err := f.saveAs(f.a, teamActor(f.staff), in)
	wantCode(t, "without a request", err, "change_request_required")
	other := f.onRequest(f.a, f.user("internal"))
	other.UserID = f.staff
	_, err = f.saveAs(f.a, other, in)
	wantCode(t, "another person's request", err, "change_request_invalid")

	a := f.onRequest(f.a, f.staff)
	short := in
	short.Text = dosaKN // the English has a description
	_, err = f.saveAs(f.a, a, short)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		t.Errorf("an incomplete translation: %v, want a validation error", err)
	}
	if n := f.rowsOf(f.a, translation.StateDraft); n != 0 {
		t.Errorf("%d drafts left by the refused saves", n)
	}

	saved, err := f.saveAs(f.a, a, in)
	if err != nil {
		t.Fatal(err)
	}
	if saved.State != translation.StateApproved {
		t.Errorf("saved as %s, want approved", saved.State)
	}
	f.wantState("the row", saved.ID, translation.StateApproved)
	var capacity, channel string
	var request uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(),
		`SELECT approver_capacity, channel, change_request_id FROM approvals WHERE target_id = $1`, saved.ID).Scan(&capacity, &channel, &request); err != nil {
		t.Fatal(err)
	}
	if capacity != "menuly_on_request" || channel != "in_app_save_and_approve" || request != *a.Request {
		t.Errorf("approval %s %s %s", capacity, channel, request)
	}
	f.wantTold(f.a, *a.Request, "item", item, 1)
}

// wantTold fails unless the Owner is told of n translation changes of subject.
func (f *migFx) wantTold(rid, request uuid.UUID, subjectType string, subject uuid.UUID, n int) {
	f.t.Helper()
	var got int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM team_changes t JOIN audit_logs a ON a.event_id = t.event_id AND a.restaurant_id = t.restaurant_id
		WHERE t.restaurant_id = $1 AND t.change_request_id = $2 AND t.kind = 'translation' AND t.subject_type = $3 AND t.subject_id = $4
		  AND a.event_name = 'approval.recorded'`, rid, request, subjectType, subject).Scan(&got); err != nil {
		f.t.Fatal(err)
	}
	if got != n {
		f.t.Errorf("the Owner is told %d times of %s %s, want %d", got, subjectType, subject, n)
	}
}

// A draft left over from before the approval is finished by its check.
func TestCheckAfterOnboardingApproves(t *testing.T) {
	f := newMigFx(t)
	draft := f.draft(f.a, f.staff, categorySub(f.cat[f.a]), nil, mealKN)
	f.endOnboarding(f.a)

	wantCode(t, "without a request", f.check(f.a, f.staff, seen(draft)), "change_request_required")
	a := f.onRequest(f.a, f.staff)
	err := f.team(f.a, f.staff, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Check(ctx, tx, f.a, a, "kn", seen(draft), now)
	})
	if err != nil {
		t.Fatal(err)
	}
	f.wantState("the row", draft.ID, translation.StateApproved)
	f.wantTold(f.a, *a.Request, "category", f.cat[f.a], 1)
}

func TestStillCorrect(t *testing.T) {
	f := newMigFx(t)
	reviewer := f.user("internal")

	// In onboarding the copy is checked and waits for the onboarding approval.
	old := f.outdated(f.a, dosaKN, "")
	if err := f.confirm(f.a, reviewer, f.still(f.a, old)); err != nil {
		t.Fatal(err)
	}
	if _, state, _, _ := f.newest(f.a); state != translation.StateChecked {
		t.Errorf("in onboarding the copy is %s, want checked", state)
	}

	later := f.outdated(f.b, crispKN, "")
	f.endOnboarding(f.b)
	list := f.still(f.b, later)
	wantCode(t, "without a request", f.confirm(f.b, reviewer, list), "change_request_required")
	a := f.onRequest(f.b, reviewer)
	err := f.team(f.b, reviewer, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Confirm(ctx, tx, f.b, a, "kn", list, now)
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, state, _, _ := f.newest(f.b); state != translation.StateApproved {
		t.Errorf("after onboarding the copy is %s, want approved", state)
	}
}

func TestPublishableOnlyPickedLanguages(t *testing.T) {
	f := newMigFx(t)
	f.approvedIn(f.a, "kn", categorySub(f.cat[f.a]))
	f.pick(f.a, "en", "ta")
	if got := f.publishable(f.a); len(got) != 0 {
		t.Errorf("publishable %v of a language switched off", got)
	}
}

func TestTeamLanguagesNeedRequestAfterOnboarding(t *testing.T) {
	x := newLhx(t)
	admin := x.as("menuly_admin")
	path := adminPath(x.a, "/languages")
	put := func(c client, from, to []string) (int, string) {
		rec := x.send(c, http.MethodPut, path, map[string]any{"from": from, "enabled": to})
		return rec.Code, rec.Body.String()
	}
	told := func() (n int) {
		t.Helper()
		if err := x.d.Admin.QueryRow(context.Background(),
			`SELECT count(*) FROM team_changes WHERE restaurant_id = $1 AND kind = 'languages'`, x.a).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	x.pick(x.a, "en")
	if code, body := put(admin, []string{"en"}, []string{"en", "kn"}); code != http.StatusOK {
		t.Fatalf("in onboarding: %d %s", code, body)
	}
	if told() != 0 {
		t.Error("the Owner is told of a change before the menu was approved")
	}

	x.endOnboarding(x.a)
	rec := x.send(admin, http.MethodPut, path, map[string]any{"from": []string{"en", "kn"}, "enabled": []string{"en"}})
	expect(t, "without a request", rec, http.StatusConflict, "change_request_required")
	rec = x.send(admin, http.MethodPost, adminPath(x.a, "/change-requests"), map[string]any{
		"asked_by": "The Owner", "asked_via": "phone", "asked_at": "2026-01-05T10:00:00Z", "note": "Asked on the phone."})
	expect(t, "record the request", rec, http.StatusCreated, "")
	admin.request = idOf(t, rec)
	if code, body := put(admin, []string{"en", "kn"}, []string{"en"}); code != http.StatusOK {
		t.Fatalf("with a request: %d %s", code, body)
	}
	if told() != 1 {
		t.Errorf("the Owner is told %d times, want 1", told())
	}
}
