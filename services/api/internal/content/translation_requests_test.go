package content_test

// Tests of review requests of one language (D-51, D-113): sending, the
// restaurant's decisions, on behalf and recorded external approvals, the races
// with English changes and the read model. They run against
// MENULY_TEST_DATABASE_URL and are skipped without it.

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var trText = map[string]string{"kn": "ಮಸಾಲೆ ದೋಸೆ", "hi": "मसाला दोसा", "ta": "மசாலா தோசை"}

func itemSubject(id uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectItem, ID: id}
}

// dish is a new item of restaurant A whose English "Masala Dosa" is approved.
func (f *rvFx) dish() uuid.UUID {
	id, _ := f.item(f.a, 0, "approved")
	return id
}

// draftTr saves a translation of s in locale by f.admin, over open when given.
func (f *rvFx) draftTr(locale string, s translation.Subject, open *translation.Translation) translation.Translation {
	f.t.Helper()
	var out translation.Translation
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		_, hash, _, err := translation.Source(ctx, tx, f.a, s, false)
		if err != nil {
			return err
		}
		in := translation.SaveInput{Locale: locale, Subject: s, SourceSHA256: hash, Text: translation.Text{Name: trText[locale]}}
		if open != nil {
			in.OpenID, in.Version = &open.ID, open.Version
		}
		out, err = translation.Save(ctx, tx, f.a, f.admin, in, t0)
		return err
	})
	if err != nil {
		f.t.Fatalf("save %s %+v: %v", locale, s, err)
	}
	return out
}

func (f *rvFx) checkedTr(locale string, s translation.Subject) translation.Translation {
	f.t.Helper()
	out := f.draftTr(locale, s, nil)
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Check(ctx, tx, f.a, f.admin, locale, []translation.Seen{{ID: out.ID, SHA256: out.ContentSHA256}}, t0)
	})
	if err != nil {
		f.t.Fatalf("check: %v", err)
	}
	return out
}

// selects has the restaurant approve locale itself.
func (f *rvFx) selects(locale, from, to string) error {
	return f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) error {
		return translation.SetApprover(ctx, tx, f.a, f.owner, locale, from, to, t0)
	})
}

func (f *rvFx) mustSelect(locales ...string) {
	f.t.Helper()
	for _, l := range locales {
		if err := f.selects(l, translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *rvFx) sendTr(locale string, ids ...uuid.UUID) (content.ReviewRequest, []uuid.UUID, error) {
	var out content.ReviewRequest
	var to []uuid.UUID
	err := f.as(f.admin, true, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, to, err = content.SendTranslations(ctx, tx, f.a, f.admin, locale, "Kannada", nil, ids, t0)
		return err
	})
	return out, to, err
}

// sent sends checked translations of locale, which the restaurant approves.
func (f *rvFx) sent(locale string, trs ...translation.Translation) uuid.UUID {
	f.t.Helper()
	var ids []uuid.UUID
	for _, tr := range trs {
		ids = append(ids, tr.ID)
	}
	r, _, err := f.sendTr(locale, ids...)
	if err != nil {
		f.t.Fatalf("send: %v", err)
	}
	return r.ID
}

func (f *rvFx) decision(request uuid.UUID, tr translation.Translation, decision, comment string) content.Decision {
	return content.Decision{TargetID: f.targetID(request, tr.ID), Decision: decision, SHA256: [32]byte(tr.ContentSHA256), Comment: comment}
}

func (f *rvFx) trState(id uuid.UUID) (state string) {
	f.t.Helper()
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state FROM translations WHERE id = $1`, id).Scan(&state); err != nil {
		f.t.Fatal(err)
	}
	return state
}

type trApproval struct {
	TargetType, Capacity, Channel string
	Approver                      uuid.UUID
	Recorder                      *uuid.UUID
	ApprovedAt                    time.Time
}

func (f *rvFx) trApprovals(id uuid.UUID) []trApproval {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(),
		`SELECT target_type, approver_capacity, channel, approver_user_id, recorded_by_user_id, approved_at FROM approvals WHERE target_id = $1`, id)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[trApproval])
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func wantAppCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != code {
		t.Errorf("%s: %v, want %q", what, err, code)
	}
}

func (f *rvFx) external(request, recorder, approver uuid.UUID, ev *content.Evidence, ds ...content.Decision) error {
	return f.as(recorder, true, func(ctx context.Context, tx pgx.Tx) error {
		return content.RecordExternalTranslations(ctx, tx, f.a, request, approver, recorder, *ev, ds, t0.Add(time.Hour))
	})
}

// rename changes the item's English by the Owner's Save Changes & Approve.
func (f *rvFx) rename(item uuid.UUID, name string) error {
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: f.owner})
	_, _, err := (&catalog.Service{Pool: f.d.Pools.Tenant}).SaveAndApprove(ctx, f.a, item, catalog.Actor{UserID: f.owner},
		catalog.DraftInput{Content: content.ItemContent{NameEN: name}}, catalog.Approval{Capacity: content.CapacityRestaurantApprover, HasDietary: true})
	return err
}

func TestSendTranslations(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	b := f.checkedTr("kn", translation.Subject{Type: translation.SubjectCategory, ID: f.catOf[f.a]})

	req, to, err := f.sendTr("kn", a.ID, b.ID)
	if err != nil {
		t.Fatal(err)
	}
	if req.State != content.ReviewSent || req.Locale == nil || *req.Locale != "kn" || req.TargetCount != 2 || req.PendingCount != 2 {
		t.Errorf("request %+v", req)
	}
	for _, id := range []uuid.UUID{a.ID, b.ID} {
		if got := f.trState(id); got != translation.StateAwaitingApproval {
			t.Errorf("state %s", got)
		}
	}
	for tr, typ := range map[*translation.Translation]string{&a: "item_translation", &b: "text_translation"} {
		row := f.targetRow(req.ID, tr.ID)
		if row.TargetType != typ || !slices.Equal(row.Hash, tr.ContentSHA256[:]) || row.Decision != "pending" {
			t.Errorf("target %+v", row)
		}
	}
	slices.SortFunc(to, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	want := []uuid.UUID{f.owner, f.manager}
	slices.SortFunc(want, func(x, y uuid.UUID) int { return slices.Compare(x[:], y[:]) })
	if !slices.Equal(to, want) {
		t.Errorf("emailed %v, want the Owner and the Manager", to)
	}
}

func TestSendMenulyLanguageRefused(t *testing.T) {
	f := newRvFx(t)
	a := f.checkedTr("kn", itemSubject(f.dish()))
	_, _, err := f.sendTr("kn", a.ID)
	wantAppCode(t, "a language Menuly approves", err, "language_not_restaurant")
	_, _, err = f.sendTr("xx", a.ID)
	wantAppCode(t, "a language there is not", err, "not_found")
}

func TestSendUncheckedRefused(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	draft := f.draftTr("kn", itemSubject(f.dish()), nil)
	checked := f.checkedTr("kn", itemSubject(f.dish()))
	_, _, err := f.sendTr("kn", checked.ID, draft.ID)
	wantField(t, "a draft", err, "translation_ids[1]", "translation_not_checked")
	_, _, err = f.sendTr("kn", checked.ID, checked.ID)
	wantField(t, "twice", err, "translation_ids[1]", "translation_duplicate")
	_, _, err = f.sendTr("kn")
	wantField(t, "nothing", err, "translation_ids", "translations_required")
	_, _, err = f.sendTr("kn", uuid.New())
	wantAppCode(t, "an unknown translation", err, "not_found")
	if got := f.trState(checked.ID); got != translation.StateChecked {
		t.Errorf("a refused send changed the checked row: %s", got)
	}
}

func TestSendRacesEnglishChange(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	for round := range 20 {
		item := f.dish()
		tr := f.checkedTr("kn", itemSubject(item))
		var req content.ReviewRequest
		for _, res := range race(t, 2, func(i int) (err error) {
			if i == 0 {
				req, _, err = f.sendTr("kn", tr.ID)
				return err
			}
			return f.rename(item, "Rava Dosa")
		}) {
			var ae *apperr.Error
			refused := errors.As(res.err, &ae) && (res.who == 0 && ae.Fields["translation_ids[0]"] == "translation_not_checked" ||
				res.who == 1 && ae.Code == "in_open_review")
			if res.err != nil && !refused {
				t.Fatalf("round %d, worker %d: %v", round, res.who, res.err)
			}
		}
		// Never a translation waiting with English that is no longer approved.
		var stale int
		if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM translations tr
			JOIN menu_items i ON i.id = tr.item_id JOIN menu_item_revisions r ON r.id = i.approved_revision_id
			WHERE tr.id = $1 AND tr.state = 'awaiting_approval' AND r.name_en <> 'Masala Dosa'`, tr.ID).Scan(&stale); err != nil {
			t.Fatal(err)
		}
		if stale != 0 {
			t.Fatalf("round %d: a translation of the old English waits (request %s)", round, req.ID)
		}
	}
}

func TestApproveAllTranslations(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	b := f.checkedTr("kn", translation.Subject{Type: translation.SubjectCategory, ID: f.catOf[f.a]})
	req := f.sent("kn", a, b)

	if _, err := f.decideAsOwner(req, []content.Decision{f.decision(req, a, "approved", ""), f.decision(req, b, "approved", "")}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if row := f.row(req); row.State != content.ReviewCompleted || row.Approved != 2 || row.Pending != 0 {
		t.Errorf("request %+v", row)
	}
	for id, typ := range map[uuid.UUID]string{a.ID: "item_translation", b.ID: "text_translation"} {
		if got := f.trState(id); got != translation.StateApproved {
			t.Errorf("state %s", got)
		}
		got := f.trApprovals(id)
		if len(got) != 1 || got[0].TargetType != typ || got[0].Capacity != "restaurant_approver" || got[0].Channel != "in_app_review" || got[0].Approver != f.owner {
			t.Errorf("approvals %+v", got)
		}
		if row := f.targetRow(req, id); row.Decision != "approved" || row.Approval == nil {
			t.Errorf("target %+v", row)
		}
	}
	var linked int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE event_name = 'approval.recorded'
		AND payload->>'review_request_id' = $1 AND payload->>'seconds_since_sent' = '3600'`, req.String()).Scan(&linked); err != nil || linked != 2 {
		t.Errorf("approval.recorded with the request: %d, %v", linked, err)
	}
}

func TestRequestChangesOnOneTranslation(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	item := f.dish()
	a := f.checkedTr("kn", itemSubject(item))
	b := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a, b)

	notices, err := f.decideAsOwner(req, []content.Decision{f.decision(req, a, "changes_requested", "Use the local word"), f.decision(req, b, "approved", "")}, t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(notices) != 1 || !notices[0].Translation || !slices.Equal(notices[0].Users, []uuid.UUID{f.admin}) {
		t.Errorf("notices %+v", notices)
	}
	if row := f.row(req); row.State != content.ReviewPartiallyCompleted || row.Changes != 1 || row.Approved != 1 {
		t.Errorf("request %+v", row)
	}
	var comment string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT review_comment FROM translations WHERE id = $1 AND state = 'changes_requested'`, a.ID).Scan(&comment); err != nil || comment != "Use the local word" {
		t.Errorf("comment %q, %v", comment, err)
	}
	// The next save is a new row that starts with the earlier editors.
	current := translation.Translation{ID: a.ID}
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT version FROM translations WHERE id = $1`, a.ID).Scan(&current.Version); err != nil {
		t.Fatal(err)
	}
	next := f.draftTr("kn", itemSubject(item), &current)
	var editors []uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT editors FROM translations WHERE id = $1`, next.ID).Scan(&editors); err != nil {
		t.Fatal(err)
	}
	if next.ID == a.ID || !slices.Contains(editors, f.admin) {
		t.Errorf("new row %s, editors %v", next.ID, editors)
	}
}

func TestOnBehalfTranslationNeedsEvidence(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	by := content.Approver{UserID: f.platformOwner, Internal: true}

	_, err := f.decideAs(by, nil, req, []content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour))
	wantField(t, "no evidence", err, "evidence", "evidence_required")

	_, err = f.decideAs(by, f.evidence(f.owner, t0.Add(-time.Hour)), req, []content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour))
	wantField(t, "agreed before the send", err, "evidence.agreed_at", "agreed_at_invalid")

	if _, err := f.decideAs(by, f.evidence(f.owner, t0.Add(time.Minute)), req, []content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := f.trApprovals(a.ID)
	if len(got) != 1 || got[0].Capacity != "menuly_on_behalf" || got[0].Channel != "internal_on_behalf" || got[0].Approver != f.platformOwner {
		t.Errorf("approvals %+v", got)
	}
}

func TestOnBehalfTranslationRefusedForEditor(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	_, err := f.decideAs(content.Approver{UserID: f.admin, Internal: true}, f.evidence(f.owner, t0.Add(time.Minute)), req,
		[]content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour))
	wantAppCode(t, "the translator", err, "own_edit")
}

func TestExternalTranslationApproval(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	agreed := t0.Add(time.Minute)

	wantField(t, "a Staff member as approver",
		f.external(req, f.platformOwner, f.other, f.evidence(f.other, agreed), f.decision(req, a, "approved", "")), "approver_user_id", "approver_invalid")
	wantField(t, "changes are not recorded this way",
		f.external(req, f.platformOwner, f.owner, f.evidence(f.owner, agreed), f.decision(req, a, "changes_requested", "no")), "translations[0].decision", "decision_invalid")
	if err := f.external(req, f.platformOwner, f.owner, f.evidence(f.owner, agreed), f.decision(req, a, "approved", "")); err != nil {
		t.Fatal(err)
	}
	got := f.trApprovals(a.ID)
	if len(got) != 1 || got[0].Capacity != "restaurant_approver" || got[0].Channel != "external_recorded" || got[0].Approver != f.owner ||
		got[0].Recorder == nil || *got[0].Recorder != f.platformOwner || !got[0].ApprovedAt.Equal(agreed) {
		t.Errorf("approvals %+v", got)
	}
	if row := f.row(req); row.State != content.ReviewCompleted {
		t.Errorf("request %+v", row)
	}
}

func TestExternalTranslationRefusedForEditor(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	err := f.external(req, f.admin, f.owner, f.evidence(f.owner, t0.Add(time.Minute)), f.decision(req, a, "approved", ""))
	wantAppCode(t, "the translator records", err, "own_edit")
}

// Who agreed to a translation holds translation.approve, as in the app: a role
// with content.approve only is not enough.
func TestAgreementNeedsTranslationApprove(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	role := uuid.New()
	f.exec(`INSERT INTO roles (id, key, name, scope) VALUES ($1, 'approver_only', 'Approver', 'restaurant')`, role)
	f.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'dashboard.view'), ($1, 'content.approve')`, role)
	f.exec(`UPDATE restaurant_memberships SET role_id = $1 WHERE restaurant_id = $2 AND user_id = $3`, role, f.a, f.manager)
	agreed := t0.Add(time.Minute)

	_, err := f.decideAs(content.Approver{UserID: f.platformOwner, Internal: true}, f.evidence(f.manager, agreed), req,
		[]content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour))
	wantField(t, "on behalf", err, "evidence.agreed_by_user_id", "agreed_by_invalid")
	wantField(t, "recorded",
		f.external(req, f.platformOwner, f.manager, f.evidence(f.manager, agreed), f.decision(req, a, "approved", "")), "approver_user_id", "approver_invalid")
	if got := f.trApprovals(a.ID); len(got) != 0 {
		t.Errorf("approvals %+v", got)
	}
}

func TestExternalOnItemRequestIsNotFound(t *testing.T) {
	f := newRvFx(t)
	d := f.target("awaiting_approval")
	req := f.mustCreate("Menu", d.ID)
	f.mustSend(req, t0)
	err := f.external(req.ID, f.platformOwner, f.owner, f.evidence(f.owner, t0.Add(time.Minute)), f.approve(req.ID, d))
	wantAppCode(t, "a request of items", err, "not_found")
}

func TestDecisionAfterEnglishChangeConflicts(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	item := f.dish()
	a := f.checkedTr("kn", itemSubject(item))
	b := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a, b)
	seenA := f.decision(req, a, "approved", "")

	if err := f.rename(item, "Rava Dosa"); err != nil {
		t.Fatal(err)
	}
	_, err := f.decideAsOwner(req, []content.Decision{seenA, f.decision(req, b, "approved", "")}, t0.Add(time.Hour))
	wantAppCode(t, "the set-aside target", err, "target_decided")
	if got := f.trState(b.ID); got != translation.StateAwaitingApproval {
		t.Errorf("all or none: %s", got)
	}
	if got := f.trApprovals(a.ID); len(got) != 0 {
		t.Errorf("approved against new English: %+v", got)
	}
}

type stmt struct {
	sql  string
	args []any
}

// inTx runs the statements as the superuser in one transaction, so deferred
// rules are checked at its commit.
func (f *rvFx) inTx(list ...stmt) {
	f.t.Helper()
	ctx := context.Background()
	tx, err := f.d.Admin.Begin(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, s := range list {
		if _, err := tx.Exec(ctx, s.sql, s.args...); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		f.t.Fatal(err)
	}
}

// TestDecisionOnStaleEnglishConflicts: a release without translations changed
// the English and set nothing aside; the approval is refused.
func TestDecisionOnStaleEnglishConflicts(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	item := f.dish()
	a := f.checkedTr("kn", itemSubject(item))
	req := f.sent("kn", a)
	rev := uuid.New()
	f.inTx(
		stmt{`UPDATE menu_item_revisions SET state = 'superseded' WHERE item_id = $1`, []any{item}},
		stmt{`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
			VALUES ($1, $2, $3, 2, 'Rava Dosa', $4, $5, 'approved')`, []any{rev, f.a, item, itemSHA[:], f.owner}},
		stmt{`UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, []any{rev, item}},
	)

	_, err := f.decideAsOwner(req, []content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour))
	wantAppCode(t, "stale English", err, "source_changed")
}

func TestDecideLabelOutOfUse(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	item, entries := f.listed()
	label := f.checkedTr("kn", translation.Subject{Type: translation.SubjectLabel, Label: "Size 0"})
	req := f.sent("kn", label)
	f.exec(`UPDATE menu_item_price_entries SET label_custom = 'Small' WHERE id = $1 AND item_id = $2`, entries[0], item)

	if _, err := f.decideAsOwner(req, []content.Decision{f.decision(req, label, "approved", "")}, t0.Add(time.Hour)); err != nil {
		t.Fatalf("the request must be able to close: %v", err)
	}
}

func TestSendRacesLanguageChange(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	for round := range 20 {
		tr := f.checkedTr("kn", itemSubject(f.dish()))
		for _, res := range race(t, 2, func(i int) error {
			if i == 0 {
				_, _, err := f.sendTr("kn", tr.ID)
				return err
			}
			return f.selects("kn", translation.ApproverRestaurant, translation.ApproverMenuly)
		}) {
			var ae *apperr.Error
			sendLost := res.who == 0 && errors.As(res.err, &ae) && ae.Code == "language_not_restaurant"
			if res.err != nil && !sendLost {
				t.Fatalf("round %d, worker %d: %v", round, res.who, res.err)
			}
		}
		if err := f.selects("kn", translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
			t.Fatal(err)
		}
	}
}

// expectedRaceLoss says whether err is what the loser of a decision race gets:
// never a deadlock.
func expectedRaceLoss(err error) bool {
	var ae *apperr.Error
	return errors.As(err, &ae) && slices.Contains([]string{"target_decided", "review_closed", "in_open_review", "content_changed", "revision_state"}, ae.Code)
}

func TestEnglishApprovalAndTranslationDecisionDoNotDeadlock(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	for round := range 50 {
		item := f.dish()
		tr := f.checkedTr("kn", itemSubject(item))
		req := f.sent("kn", tr)
		decision := f.decision(req, tr, "approved", "")
		for _, res := range race(t, 2, func(i int) error {
			if i == 0 {
				_, err := f.decideAsOwner(req, []content.Decision{decision}, t0.Add(time.Hour))
				return err
			}
			return f.rename(item, "Rava Dosa")
		}) {
			if res.err != nil && !expectedRaceLoss(res.err) {
				t.Fatalf("round %d, worker %d: %v", round, res.who, res.err)
			}
		}
		want := []string{translation.StateOutdated, translation.StateDraft}
		if got := f.trState(tr.ID); !slices.Contains(want, got) {
			t.Fatalf("round %d: %s after the English changed", round, got)
		}
	}
}

func TestTwoRequestsCrossingItemsDoNotDeadlock(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn", "hi")
	for round := range 50 {
		a, b := f.dish(), f.dish()
		knA, knB := f.checkedTr("kn", itemSubject(a)), f.checkedTr("kn", itemSubject(b))
		hiB, hiA := f.checkedTr("hi", itemSubject(b)), f.checkedTr("hi", itemSubject(a))
		kn, hi := f.sent("kn", knA, knB), f.sent("hi", hiB, hiA)
		da, db := f.draft(a, f.manager, false, plain), f.draft(b, f.manager, false, plain)
		items := f.mustCreate(fmt.Sprintf("Round %d", round), db.ID, da.ID)
		f.mustSend(items, t0)

		work := [][]content.Decision{
			{f.approve(items.ID, db), f.approve(items.ID, da)},
			{f.decision(kn, knA, "approved", ""), f.decision(kn, knB, "approved", "")},
			{f.decision(hi, hiB, "approved", ""), f.decision(hi, hiA, "approved", "")},
		}
		requests := []uuid.UUID{items.ID, kn, hi}
		for _, res := range race(t, 3, func(i int) error {
			_, err := f.decideAsOwner(requests[i], work[i], t0.Add(time.Hour))
			return err
		}) {
			if res.err != nil && !expectedRaceLoss(res.err) {
				t.Fatalf("round %d, worker %d: %v", round, res.who, res.err)
			}
		}
	}
}

func TestCancelReturnsTranslationsToChecked(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	if err := f.cancel(req, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := f.trState(a.ID); got != translation.StateChecked {
		t.Errorf("state %s", got)
	}
	var events int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE target_id = $1
		AND event_name = 'translation.state_changed' AND payload->>'from' = 'awaiting_approval' AND payload->>'to' = 'checked'`, a.ID).Scan(&events); err != nil || events != 1 {
		t.Errorf("events: %d, %v", events, err)
	}
	// Sent once, the text never changes again: the next save is a new row.
	var version int32
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT version FROM translations WHERE id = $1`, a.ID).Scan(&version); err != nil {
		t.Fatal(err)
	}
	var item uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT item_id FROM translations WHERE id = $1`, a.ID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	if next := f.draftTr("kn", itemSubject(item), &translation.Translation{ID: a.ID, Version: version}); next.ID == a.ID {
		t.Error("a sent text was rewritten")
	}
}

func TestSelectionChangeKeepsSentRequest(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	if err := f.selects("kn", translation.ApproverRestaurant, translation.ApproverMenuly); err != nil {
		t.Fatal(err)
	}
	if _, err := f.decideAsOwner(req, []content.Decision{f.decision(req, a, "approved", "")}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
}

func (f *rvFx) detail(id uuid.UUID) content.ReviewDetail {
	f.t.Helper()
	var d content.ReviewDetail
	err := f.as(f.owner, false, func(ctx context.Context, tx pgx.Tx) (err error) {
		d, err = content.GetReview(ctx, tx, f.a, id)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return d
}

func TestItemRequestUnchanged(t *testing.T) {
	f := newRvFx(t)
	d := f.target("awaiting_approval")
	req := f.mustCreate("Menu", d.ID)
	got := f.detail(req.ID)
	if got.Locale != nil || len(got.Translations) != 0 || len(got.Targets) != 1 {
		t.Errorf("locale %v, %d translations, %d targets", got.Locale, len(got.Translations), len(got.Targets))
	}
}

func TestTranslationRequestDetail(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	item := f.dish()
	// An approved translation that the request's text would replace.
	old := f.checkedTr("kn", itemSubject(item))
	first := f.sent("kn", old)
	if _, err := f.decideAsOwner(first, []content.Decision{f.decision(first, old, "approved", "")}, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	next := f.checkedTr("kn", itemSubject(item))
	req := f.sent("kn", next)

	got := f.detail(req)
	if got.Locale == nil || *got.Locale != "kn" || len(got.Targets) != 0 || len(got.Translations) != 1 {
		t.Fatalf("detail %+v", got)
	}
	tr := got.Translations[0]
	if tr.TranslationID != next.ID || tr.Decision != "pending" || tr.SubjectType != translation.SubjectItem || tr.Source.Name != "Masala Dosa" ||
		tr.Text.Name != trText["kn"] || tr.Live == nil || tr.Live.Name != trText["kn"] || tr.SHA256 != [32]byte(next.ContentSHA256) {
		t.Errorf("target %+v", tr)
	}
}

func TestTranslationRequestIsolation(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	other := func(fn func(ctx context.Context, tx pgx.Tx) error) error {
		return f.tenant(f.b, fn)
	}
	wantAppCode(t, "read", other(func(ctx context.Context, tx pgx.Tx) error {
		_, err := content.GetReview(ctx, tx, f.b, req)
		return err
	}), "not_found")
	wantAppCode(t, "decide", other(func(ctx context.Context, tx pgx.Tx) error {
		_, err := content.DecideReview(ctx, tx, f.b, req, content.Approver{UserID: f.foreign}, nil,
			[]content.Decision{f.decision(req, a, "approved", "")}, t0)
		return err
	}), "not_found")
	wantAppCode(t, "cancel", other(func(ctx context.Context, tx pgx.Tx) error {
		return content.CancelReview(ctx, tx, f.b, req, 2, t0)
	}), "not_found")
	b := f.checkedTr("kn", itemSubject(f.dish()))
	err := other(func(ctx context.Context, tx pgx.Tx) error {
		if err := translation.SetApprover(ctx, tx, f.b, f.foreign, "kn", translation.ApproverMenuly, translation.ApproverRestaurant, t0); err != nil {
			return err
		}
		_, _, err := content.SendTranslations(ctx, tx, f.b, f.admin, "kn", "Menu", nil, []uuid.UUID{b.ID}, t0)
		return err
	})
	if err == nil {
		t.Error("restaurant B sent restaurant A's translation")
	}
}

func TestPatchTranslationRequest(t *testing.T) {
	f := newRvFx(t)
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)

	who := f.adminB
	got, err := f.update(req, f.row(req).Version, content.ReviewPatch{SetAssignee: true, Assignee: &who})
	if err != nil || got.AssignedTo == nil || *got.AssignedTo != who {
		t.Errorf("assignee: %+v, %v", got, err)
	}
	title := "Other"
	_, err = f.update(req, f.row(req).Version, content.ReviewPatch{Title: &title})
	wantAppCode(t, "title", err, "review_state")
	d := f.target("draft")
	_, err = f.update(req, f.row(req).Version, content.ReviewPatch{Revisions: &[]uuid.UUID{d.ID}})
	wantAppCode(t, "targets", err, "review_state")
}

func TestDecideTranslationsNeedsCapability(t *testing.T) {
	x := newRhx(t)
	f := x.f
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)

	// A role with content.approve only: it reads review requests of items, not of translations.
	role := uuid.New()
	f.exec(`INSERT INTO roles (id, key, name, scope) VALUES ($1, 'approver_only', 'Approver', 'restaurant')`, role)
	f.exec(`INSERT INTO role_capabilities (role_id, capability) VALUES ($1, 'dashboard.view'), ($1, 'content.approve')`, role)
	f.exec(`UPDATE restaurant_memberships SET role_id = $1 WHERE restaurant_id = $2 AND user_id = $3`, role, f.a, f.manager)

	body := map[string]any{"decisions": []any{map[string]any{"target_id": f.targetID(req, a.ID), "decision": "approved", "content_sha256": fmt.Sprintf("%x", a.ContentSHA256[:])}}}
	manager := x.restaurantClient(f.manager)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{http.MethodGet, rrPath(f.a, false, "/"+req.String()), nil},
		{http.MethodPost, rrPath(f.a, false, "/"+req.String()+"/decisions"), body},
	} {
		rec := x.send(manager, c.method, c.path, c.body)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s %s: %d %s", c.method, c.path, rec.Code, rec.Body.String())
		}
	}
	owner := x.restaurantClient(f.owner)
	if rec := x.send(owner, http.MethodGet, rrPath(f.a, false, "/"+req.String()), nil); rec.Code != http.StatusOK {
		t.Fatalf("owner detail: %d %s", rec.Code, rec.Body.String())
	}
	if rec := x.send(owner, http.MethodPost, rrPath(f.a, false, "/"+req.String()+"/decisions"), body); rec.Code != http.StatusNoContent {
		t.Errorf("owner decision: %d %s", rec.Code, rec.Body.String())
	}
}

func TestExternalTranslationRoute(t *testing.T) {
	x := newRhx(t)
	f := x.f
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	path := rrPath(f.a, true, "/"+req.String()+"/external-approvals")
	body := map[string]any{"approver_user_id": f.owner, "evidence": hxEvidence(nil),
		"translations": []any{map[string]any{"target_id": f.targetID(req, a.ID), "content_sha256": fmt.Sprintf("%x", a.ContentSHA256[:])}}}

	if rec := x.send(x.adminClient(x.support), http.MethodPost, path, body); rec.Code != http.StatusForbidden {
		t.Errorf("Support: %d %s", rec.Code, rec.Body.String())
	}
	if rec := x.send(x.adminClient(f.platformOwner), http.MethodPost, path, body); rec.Code != http.StatusNoContent {
		t.Errorf("Platform Owner: %d %s", rec.Code, rec.Body.String())
	}
}

// TestTranslationRouteIsolation: restaurant A's translations and requests are
// not found through restaurant B's path.
func TestTranslationRouteIsolation(t *testing.T) {
	x := newRhx(t)
	f := x.f
	f.mustSelect("kn")
	req := f.sent("kn", f.checkedTr("kn", itemSubject(f.dish())))
	waiting := f.checkedTr("kn", itemSubject(f.dish()))
	if err := f.tenant(f.b, func(ctx context.Context, tx pgx.Tx) error {
		return translation.SetApprover(audit.WithActor(ctx, audit.Actor{Kind: "restaurant", UserID: f.foreign}), tx, f.b, f.foreign, "kn",
			translation.ApproverMenuly, translation.ApproverRestaurant, t0)
	}); err != nil {
		t.Fatal(err)
	}
	po := x.adminClient(f.platformOwner)
	hxExpect(t, "send through B", x.send(po, http.MethodPost, hxAdmin(f.b, "/translations/kn/review-requests"),
		map[string]any{"title": "Kannada", "translation_ids": []any{waiting.ID}}), http.StatusNotFound, "not_found")
	hxExpect(t, "record through B", x.send(po, http.MethodPost, rrPath(f.b, true, "/"+req.String()+"/external-approvals"),
		map[string]any{"approver_user_id": f.foreign, "evidence": hxEvidence(nil),
			"translations": []any{map[string]any{"target_id": uuid.New(), "content_sha256": fmt.Sprintf("%x", waiting.ContentSHA256[:])}}}),
		http.StatusNotFound, "not_found")
	if got := f.trState(waiting.ID); got != translation.StateChecked {
		t.Errorf("state %s", got)
	}
}

// TestDecisionNotifiesTranslationEditors: a change requested through the route
// names the editors to email and the time of the batch.
func TestDecisionNotifiesTranslationEditors(t *testing.T) {
	x := newRhx(t)
	f := x.f
	f.mustSelect("kn")
	a := f.checkedTr("kn", itemSubject(f.dish()))
	req := f.sent("kn", a)
	body := map[string]any{"decisions": []any{map[string]any{"target_id": f.targetID(req, a.ID), "decision": "changes_requested",
		"comment": "Use the local word", "content_sha256": fmt.Sprintf("%x", a.ContentSHA256[:])}}}
	hxExpect(t, "owner decision", x.send(x.restaurantClient(f.owner), http.MethodPost, rrPath(f.a, false, "/"+req.String()+"/decisions"), body),
		http.StatusNoContent, "")
	got := x.notes.translations
	if len(got) != 1 || got[0].Request != req || got[0].DecidedAt.IsZero() || !slices.Equal(got[0].Users, []uuid.UUID{f.admin}) || len(x.notes.changes) != 0 {
		t.Errorf("notices %+v, %+v", got, x.notes.changes)
	}
}
