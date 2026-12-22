package translation_test

// Tests of drafting, Menuly's check and approval, "Still correct" and the sheet
// (D-17, D-51, D-64, D-111, D-112). They run against MENULY_TEST_DATABASE_URL
// and are skipped without it.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

func itemSub(id uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectItem, ID: id}
}

func categorySub(id uuid.UUID) translation.Subject {
	return translation.Subject{Type: translation.SubjectCategory, ID: id}
}

func labelSub(label string) translation.Subject {
	return translation.Subject{Type: translation.SubjectLabel, Label: label}
}

var (
	dosaKN   = translation.Text{Name: "ಮಸಾಲೆ ದೋಸೆ"}
	crispKN  = translation.Text{Name: "ಗರಿಗರಿ ದೋಸೆ"}
	mealKN   = translation.Text{Name: "ಊಟ"}
	familyKN = translation.Text{Name: "ಕುಟುಂಬ ಪ್ಯಾಕ್"}
)

// wantCode fails unless err is the application error with this code.
func wantCode(t *testing.T, what string, err error, code string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Code != code {
		t.Errorf("%s: %v, want %q", what, err, code)
	}
}

// wantFields fails unless err is a validation error with exactly these fields.
func wantFields(t *testing.T, what string, err error, want map[string]string) {
	t.Helper()
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind != apperr.Validation {
		t.Errorf("%s: %v, want the fields %v", what, err, want)
		return
	}
	if fmt.Sprint(ae.Fields) != fmt.Sprint(want) {
		t.Errorf("%s: fields %v, want %v", what, ae.Fields, want)
	}
}

// team runs fn in a restaurant transaction of rid as the internal user by.
func (f *migFx) team(rid, by uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "internal", UserID: by, Role: "platform_owner"})
	ctx = audit.WithSource(ctx, "admin")
	return db.InRestaurantTx(ctx, f.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: by}, func(tx pgx.Tx) error { return fn(ctx, tx) })
}

func (f *migFx) sourceHash(rid uuid.UUID, s translation.Subject) [32]byte {
	f.t.Helper()
	var hash [32]byte
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) (err error) {
		_, hash, _, err = translation.Source(ctx, tx, rid, s, false)
		return err
	})
	if err != nil {
		f.t.Fatalf("source of %+v: %v", s, err)
	}
	return hash
}

// input is a save of text over the open row the translator sees, nil for none.
func (f *migFx) input(rid uuid.UUID, locale string, s translation.Subject, open *translation.Translation, text translation.Text) translation.SaveInput {
	f.t.Helper()
	in := translation.SaveInput{Locale: locale, Subject: s, SourceSHA256: f.sourceHash(rid, s), Text: text}
	if open != nil {
		in.OpenID, in.Version = &open.ID, open.Version
	}
	return in
}

func (f *migFx) save(rid, by uuid.UUID, in translation.SaveInput) (translation.Translation, error) {
	var out translation.Translation
	err := f.team(rid, by, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = translation.Save(ctx, tx, rid, by, in, now)
		return err
	})
	return out, err
}

// draft saves text in Kannada over open, or as a new row.
func (f *migFx) draft(rid, by uuid.UUID, s translation.Subject, open *translation.Translation, text translation.Text) translation.Translation {
	f.t.Helper()
	out, err := f.save(rid, by, f.input(rid, "kn", s, open, text))
	if err != nil {
		f.t.Fatalf("save %+v: %v", s, err)
	}
	return out
}

func seen(trs ...translation.Translation) []translation.Seen {
	out := make([]translation.Seen, len(trs))
	for i, t := range trs {
		out[i] = translation.Seen{ID: t.ID, SHA256: t.ContentSHA256}
	}
	return out
}

func (f *migFx) check(rid, by uuid.UUID, list []translation.Seen) error {
	return f.team(rid, by, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Check(ctx, tx, rid, by, "kn", list, now)
	})
}

func (f *migFx) approve(rid, by uuid.UUID, list []translation.Seen) error {
	return f.team(rid, by, func(ctx context.Context, tx pgx.Tx) error {
		return translation.ApproveMenuly(ctx, tx, rid, by, "kn", list, now)
	})
}

func (f *migFx) approveOwn(rid, by uuid.UUID, list []translation.Seen) error {
	return f.team(rid, by, func(ctx context.Context, tx pgx.Tx) error {
		return translation.ApproveOwn(ctx, tx, rid, by, "kn", list, now)
	})
}

func (f *migFx) discard(rid, by uuid.UUID, list []translation.Seen) error {
	return f.team(rid, by, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Discard(ctx, tx, rid, by, "kn", list, now)
	})
}

func (f *migFx) confirm(rid, by uuid.UUID, canApprove bool, list []translation.Seen) error {
	return f.team(rid, by, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Confirm(ctx, tx, rid, by, "kn", list, canApprove, now)
	})
}

func (f *migFx) sheet(rid uuid.UUID) translation.Sheet {
	f.t.Helper()
	var out translation.Sheet
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = translation.LoadSheet(ctx, tx, rid, "kn")
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *migFx) row(id uuid.UUID) (state string, editors []uuid.UUID) {
	f.t.Helper()
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, editors FROM translations WHERE id = $1`, id).Scan(&state, &editors); err != nil {
		f.t.Fatal(err)
	}
	return state, editors
}

func (f *migFx) wantState(what string, id uuid.UUID, want string) {
	f.t.Helper()
	if got, _ := f.row(id); got != want {
		f.t.Errorf("%s: state %s, want %s", what, got, want)
	}
}

// rowsOf counts the translations of rid in one state, or in any with "".
func (f *migFx) rowsOf(rid uuid.UUID, state string) int {
	f.t.Helper()
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM translations WHERE restaurant_id = $1 AND ($2 = '' OR state = $2)`, rid, state).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

// events are the recorded events of one translation, oldest first.
func (f *migFx) events(id uuid.UUID) []string {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(),
		`SELECT event_name || ' ' || coalesce(payload->>'from', '') || '>' || coalesce(payload->>'to', payload->>'approver_capacity', '')
		 FROM audit_logs WHERE target_id = $1 ORDER BY id`, id)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

type approvalRow struct {
	TargetType, Capacity, Channel string
	Approver                      uuid.UUID
}

func (f *migFx) approvals(id uuid.UUID) []approvalRow {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(),
		`SELECT a.target_type, a.approver_capacity, a.channel, a.approver_user_id FROM approvals a
		 JOIN translations t ON t.id = a.target_id AND t.content_sha256 = a.target_content_sha256 WHERE a.target_id = $1`, id)
	if err != nil {
		f.t.Fatal(err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[approvalRow])
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// newEnglish gives an item a new approved revision.
func (f *migFx) newEnglish(rid, item uuid.UUID, name, description string, ingredients []string, extra string) {
	f.t.Helper()
	rev := uuid.New()
	if ingredients == nil {
		ingredients = []string{}
	}
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, f.d.Admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'superseded' WHERE item_id = $1 AND state = 'approved'`, item); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, description_en, ingredients_en, content_sha256, created_by, state)
			SELECT $1, $2, $3, max(revision_no) + 1, $4, nullif($5, ''), $6, decode(repeat('ab', 32), 'hex'), $7, 'draft'
			FROM menu_item_revisions WHERE item_id = $3`, rev, rid, item, name, description, ingredients, f.owner); err != nil {
			return err
		}
		if extra != "" {
			if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET `+extra+` WHERE id = $1`, rev); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `UPDATE menu_item_revisions SET state = 'approved' WHERE id = $1`, rev); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE menu_items SET approved_revision_id = $1 WHERE id = $2`, rev, item)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestSaveCreatesThenUpdates(t *testing.T) {
	f := newMigFx(t)
	second := f.user("internal")
	s := itemSub(f.item[f.a])
	first := f.draft(f.a, f.staff, s, nil, translation.Text{Name: "  ಮಸಾಲೆ ದೋಸೆ  "})
	if first.State != translation.StateDraft || first.Version != 1 || first.Name != dosaKN.Name {
		t.Errorf("first save %+v", first)
	}
	want := translation.ContentHash("kn", translation.SubjectItem, f.sourceHash(f.a, s), translation.Text{Name: dosaKN.Name})
	if [32]byte(first.ContentSHA256) != want {
		t.Error("the content hash is not that of the saved text")
	}
	next := f.draft(f.a, second, s, &first, crispKN)
	if next.ID != first.ID || next.Version != 2 || next.Name != crispKN.Name {
		t.Errorf("second save %+v", next)
	}
	if _, editors := f.row(first.ID); !slices.Equal(editors, []uuid.UUID{f.staff, second}) {
		t.Errorf("editors %v", editors)
	}
	// The same person saving again is named once.
	f.draft(f.a, second, s, &next, dosaKN)
	if _, editors := f.row(first.ID); len(editors) != 2 {
		t.Errorf("editors %v", editors)
	}
	if got := f.events(first.ID); !slices.Equal(got, []string{"translation.created >draft"}) {
		t.Errorf("events %v", got)
	}
}

func TestSaveAgainstOldSourceConflicts(t *testing.T) {
	f := newMigFx(t)
	in := f.input(f.a, "kn", itemSub(f.item[f.a]), nil, dosaKN)
	f.newEnglish(f.a, f.item[f.a], "Crispy Dosa", "", nil, "")
	_, err := f.save(f.a, f.staff, in)
	wantCode(t, "a save for the earlier English", err, "source_changed")
	if n := f.rowsOf(f.a, ""); n != 0 {
		t.Errorf("%d rows", n)
	}
}

func TestSaveStaleVersionConflicts(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	first := f.draft(f.a, f.staff, s, nil, dosaKN)
	f.draft(f.a, f.staff, s, &first, crispKN)

	stale := f.input(f.a, "kn", s, &first, dosaKN) // version 1, the row is at 2
	other := stale
	other.OpenID, other.Version = ptr(uuid.New()), 2
	blind := f.input(f.a, "kn", s, nil, dosaKN) // a new row where one exists
	gone := f.input(f.a, "kn", categorySub(f.cat[f.a]), &first, mealKN)
	for name, in := range map[string]translation.SaveInput{"old version": stale, "wrong ID": other, "no ID": blind, "no open row": gone} {
		if _, err := f.save(f.a, f.staff, in); !errors.Is(err, translation.ErrVersionConflict) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if n := f.rowsOf(f.a, ""); n != 1 {
		t.Errorf("%d rows", n)
	}
}

// send puts a checked row into a request, as Task 6 will.
func (f *migFx) sendDirectly(id uuid.UUID) {
	f.t.Helper()
	f.exec(`UPDATE translations SET state = 'awaiting_approval', submitted_at = now(), version = version + 1 WHERE id = $1`, id)
}

func (f *migFx) checked(rid uuid.UUID, s translation.Subject, text translation.Text) translation.Translation {
	f.t.Helper()
	out := f.draft(rid, f.staff, s, nil, text)
	if err := f.check(rid, f.staff, seen(out)); err != nil {
		f.t.Fatalf("check: %v", err)
	}
	out.State, out.Version = translation.StateChecked, out.Version+1
	return out
}

func TestSaveOnAwaitingIsLocked(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	row := f.checked(f.a, s, dosaKN)
	f.sendDirectly(row.ID)
	row.Version++
	_, err := f.save(f.a, f.staff, f.input(f.a, "kn", s, &row, crispKN))
	wantCode(t, "a save while it waits", err, "translation_locked")
}

func TestSaveOnSentTextMakesNewRow(t *testing.T) {
	for name, back := range map[string]string{
		"changes requested": `UPDATE translations SET state = 'changes_requested', review_comment = 'shorter', version = version + 1 WHERE id = $1`,
		"request cancelled": `UPDATE translations SET state = 'checked', version = version + 1 WHERE id = $1`,
		"English changed":   `UPDATE translations SET state = 'draft', version = version + 1 WHERE id = $1`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newMigFx(t)
			second := f.user("internal")
			s := itemSub(f.item[f.a])
			sent := f.checked(f.a, s, dosaKN)
			f.sendDirectly(sent.ID)
			f.exec(back, sent.ID)
			sent.Version += 2
			next := f.draft(f.a, second, s, &sent, crispKN)
			if next.ID == sent.ID || next.Version != 1 || next.State != translation.StateDraft {
				t.Errorf("new row %+v", next)
			}
			f.wantState("the sent row", sent.ID, translation.StateDiscarded)
			if _, editors := f.row(next.ID); !slices.Equal(editors, []uuid.UUID{f.staff, second}) {
				t.Errorf("editors %v", editors)
			}
		})
	}
}

// Two first saves of a label have no row to lock: the second one finds the
// first only at the unique index.
func TestTwoFirstSavesConflict(t *testing.T) {
	f := newMigFx(t)
	f.addLabel(f.a, f.item[f.a], "Family pack")
	for name, c := range map[string]struct {
		s    translation.Subject
		text translation.Text
		like string
	}{
		"item":  {itemSub(f.item[f.a]), dosaKN, "%menu_items%for update%"},
		"label": {labelSub("Family pack"), familyKN, "%insert into translations%"},
	} {
		t.Run(name, func(t *testing.T) {
			in := f.input(f.a, "kn", c.s, nil, c.text)
			done := make(chan error, 1)
			err := f.team(f.a, f.staff, func(ctx context.Context, tx pgx.Tx) error {
				if _, err := translation.Save(ctx, tx, f.a, f.staff, in, now); err != nil {
					return err
				}
				go func() {
					err := errors.New("the goroutine did not finish")
					defer func() { done <- err }()
					_, err = f.save(f.a, f.staff, in)
				}()
				f.waitBlocked(c.like, done)
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := <-done; !errors.Is(err, translation.ErrVersionConflict) {
				t.Errorf("the second save: %v", err)
			}
		})
	}
	if n := f.rowsOf(f.a, "draft"); n != 2 {
		t.Errorf("%d drafts", n)
	}
}

// waitBlocked polls pg_stat_activity until a backend waits on a lock while
// running a statement that matches like, or fails when done delivers first or
// the deadline passes.
func (f *migFx) waitBlocked(like string, done <-chan error) {
	f.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		select {
		case err := <-done:
			f.t.Fatalf("the statement %q was not blocked (finished with %v)", like, err)
		default:
		}
		var n int
		if err := f.d.Admin.QueryRow(context.Background(),
			`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND lower(query) LIKE $1 AND datname = current_database()`, like).Scan(&n); err != nil {
			f.t.Fatal(err)
		}
		if n > 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	f.t.Fatalf("no backend ran %q while waiting on a lock", like)
}

func TestItemWithoutApprovedEnglishRefused(t *testing.T) {
	f := newMigFx(t)
	bare := uuid.New()
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 2, 'on_request')`, bare, f.a, f.cat[f.a])
	gone, _ := f.newItem(f.a)
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, gone)
	save := func(s translation.Subject) error {
		_, err := f.save(f.a, f.staff, translation.SaveInput{Locale: "kn", Subject: s, Text: dosaKN})
		return err
	}
	wantCode(t, "no approved English", save(itemSub(bare)), "english_not_approved")
	wantCode(t, "an archived item", save(itemSub(gone)), "not_found")
	wantCode(t, "B's item", save(itemSub(f.item[f.b])), "not_found")
	wantCode(t, "B's category", save(categorySub(f.cat[f.b])), "not_found")
	wantCode(t, "a label no item has", save(labelSub("Family pack")), "not_found")
	f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN) // the control
}

func TestDraftEnglishIsNotTheSource(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	before := f.sourceHash(f.a, s)
	f.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
		VALUES ($1, $2, $3, 2, 'Crispy Dosa', decode(repeat('ab', 32), 'hex'), $4, 'draft')`, uuid.New(), f.a, f.item[f.a], f.owner)
	if f.sourceHash(f.a, s) != before {
		t.Error("an open English draft changed the source")
	}
}

func TestSourceHashTextOnly(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	before := f.sourceHash(f.a, s)
	f.newEnglish(f.a, f.item[f.a], "Masala Dosa", "", nil,
		`dietary_class = 'veg', allergen_state = 'contains', allergen_codes = ARRAY['milk'], offer_valid_from = '2027-01-01'`)
	if f.sourceHash(f.a, s) != before {
		t.Error("dietary, allergen and offer data changed the source hash")
	}
	f.newEnglish(f.a, f.item[f.a], "Masala Dosa", "Crisp", nil, "")
	if f.sourceHash(f.a, s) == before {
		t.Error("a new description left the source hash")
	}
}

func TestDiscardThenConfirm(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	live := f.draft(f.a, f.staff, s, nil, dosaKN)
	if err := f.approve(f.a, f.staff, seen(live)); err != nil {
		t.Fatal(err)
	}
	f.newEnglish(f.a, f.item[f.a], "Crispy Dosa", "", nil, "")
	f.exec(`UPDATE translations SET state = 'outdated' WHERE id = $1`, live.ID)
	open := f.draft(f.a, f.staff, s, nil, crispKN)

	confirm := []translation.Seen{{ID: live.ID, SHA256: live.ContentSHA256, SourceSHA256: f.sourceHash(f.a, s)}}
	wantCode(t, "confirm beside an open row", f.confirm(f.a, f.staff, true, confirm), "translation_open")
	if err := f.discard(f.a, f.staff, seen(open)); err != nil {
		t.Fatal(err)
	}
	f.wantState("the draft", open.ID, translation.StateDiscarded)
	f.wantState("the live row", live.ID, translation.StateOutdated)
	wantCode(t, "discard again", f.discard(f.a, f.staff, seen(open)), "translation_state")
	wantCode(t, "discard a live row", f.discard(f.a, f.staff, seen(live)), "translation_state")
	if err := f.confirm(f.a, f.staff, true, confirm); err != nil {
		t.Fatal(err)
	}
	f.wantState("the old row", live.ID, translation.StateSuperseded)
}

func TestDiscardAwaitingIsLocked(t *testing.T) {
	f := newMigFx(t)
	row := f.checked(f.a, itemSub(f.item[f.a]), dosaKN)
	f.sendDirectly(row.ID)
	wantCode(t, "discard while it waits", f.discard(f.a, f.staff, seen(row)), "translation_locked")
}

func TestCheckNeedsCompleteText(t *testing.T) {
	f := newMigFx(t)
	f.newEnglish(f.a, f.item[f.a], "Masala Dosa", "Crisp", []string{"Rice", "Lentil"}, "")
	row := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, translation.Text{Ingredients: []string{"ಅಕ್ಕಿ", ""}})
	wantFields(t, "incomplete", f.check(f.a, f.staff, seen(row)), map[string]string{
		"translations[0].name": "name_required", "translations[0].description": "description_required", "translations[0].ingredients": "ingredients_count"})
	f.wantState("unchecked", row.ID, translation.StateDraft)

	full := f.draft(f.a, f.staff, itemSub(f.item[f.a]), &row,
		translation.Text{Name: dosaKN.Name, Description: "ಗರಿಗರಿ", Ingredients: []string{"ಅಕ್ಕಿ", "ಬೇಳೆ"}})
	if err := f.check(f.a, f.staff, seen(full)); err != nil {
		t.Fatal(err)
	}
	f.wantState("checked", full.ID, translation.StateChecked)
	if got := f.events(full.ID); !slices.Equal(got, []string{"translation.created >draft", "translation.state_changed draft>checked"}) {
		t.Errorf("events %v", got)
	}
	wantCode(t, "check again", f.check(f.a, f.staff, seen(full)), "translation_state")
}

func TestEditAfterCheckReturnsToDraft(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	row := f.checked(f.a, s, dosaKN)
	edited := f.draft(f.a, f.staff, s, &row, crispKN)
	if edited.ID != row.ID || edited.State != translation.StateDraft {
		t.Errorf("edited %+v", edited)
	}
	var checkedBy *uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT checked_by FROM translations WHERE id = $1`, row.ID).Scan(&checkedBy); err != nil || checkedBy != nil {
		t.Errorf("checked_by %v (%v)", checkedBy, err)
	}
	if got := f.events(row.ID); got[len(got)-1] != "translation.state_changed checked>draft" {
		t.Errorf("events %v", got)
	}
}

func TestCheckStaleHashConflicts(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	row := f.draft(f.a, f.staff, s, nil, dosaKN)
	f.draft(f.a, f.staff, s, &row, crispKN)
	wantCode(t, "the earlier text", f.check(f.a, f.staff, seen(row)), "content_changed")
	f.wantState("unchecked", row.ID, translation.StateDraft)

	other := f.draft(f.a, f.staff, categorySub(f.cat[f.a]), nil, mealKN)
	f.exec(`UPDATE menu_categories SET name_en = 'Meals' WHERE id = $1`, f.cat[f.a])
	wantCode(t, "English changed", f.check(f.a, f.staff, seen(other)), "source_changed")
}

func TestMenulyApprovesOwnTranslation(t *testing.T) {
	f := newMigFx(t)
	row := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	cat := f.checked(f.a, categorySub(f.cat[f.a]), mealKN)
	if err := f.approve(f.a, f.staff, seen(row, cat)); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		id     uuid.UUID
		target string
	}{{row.ID, "item_translation"}, {cat.ID, "text_translation"}} {
		f.wantState(c.target, c.id, translation.StateApproved)
		want := []approvalRow{{c.target, "menuly_language_approver", "in_app_review", f.staff}}
		if got := f.approvals(c.id); !slices.Equal(got, want) {
			t.Errorf("approvals %+v, want %+v", got, want)
		}
	}
	want := []string{"translation.created >draft", "approval.recorded >menuly_language_approver", "translation.state_changed draft>approved"}
	if got := f.events(row.ID); !slices.Equal(got, want) {
		t.Errorf("events %v", got)
	}
	var unchecked int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM translations WHERE state = 'approved' AND checked_by IS NULL`).Scan(&unchecked); err != nil || unchecked != 0 {
		t.Errorf("%d approved rows without a check (%v)", unchecked, err)
	}
}

func TestMenulyApproveSupersedesLive(t *testing.T) {
	f := newMigFx(t)
	s := itemSub(f.item[f.a])
	old := f.draft(f.a, f.staff, s, nil, dosaKN)
	if err := f.approve(f.a, f.staff, seen(old)); err != nil {
		t.Fatal(err)
	}
	next := f.draft(f.a, f.staff, s, nil, crispKN)
	f.wantState("the live row while a draft is open", old.ID, translation.StateApproved)
	if err := f.approve(f.a, f.staff, seen(next)); err != nil {
		t.Fatal(err)
	}
	f.wantState("old", old.ID, translation.StateSuperseded)
	f.wantState("next", next.ID, translation.StateApproved)
}

func TestMenulyApproveRestaurantLanguageRefused(t *testing.T) {
	f := newMigFx(t)
	row := f.checked(f.a, itemSub(f.item[f.a]), dosaKN)
	if err := f.setApprover(f.a, "kn", translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
		t.Fatal(err)
	}
	wantCode(t, "Menuly approves the restaurant's language", f.approve(f.a, f.staff, seen(row)), "language_not_menuly")
	f.wantState("unchanged", row.ID, translation.StateChecked)
}

func TestMenulyApproveRacesLanguageChange(t *testing.T) {
	f := newMigFx(t)
	row := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	done := make(chan error, 1)
	err := f.acting(f.a, func(ctx context.Context, tx pgx.Tx) error {
		if err := translation.SetApprover(ctx, tx, f.a, f.owner, "kn", translation.ApproverMenuly, translation.ApproverRestaurant, now); err != nil {
			return err
		}
		go func() {
			err := errors.New("the goroutine did not finish")
			defer func() { done <- err }()
			err = f.approve(f.a, f.staff, seen(row))
		}()
		f.waitBlocked("%for share%", done)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, "approval after the change", <-done, "language_not_menuly")
	f.wantState("unchanged", row.ID, translation.StateDraft)
}

func TestApproveOwnTranslation(t *testing.T) {
	f := newMigFx(t)
	if err := f.setApprover(f.a, "kn", translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
		t.Fatal(err)
	}
	draft := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	cat := f.checked(f.a, categorySub(f.cat[f.a]), mealKN)
	if err := f.approveOwn(f.a, f.staff, seen(draft, cat)); err != nil {
		t.Fatal(err)
	}
	want := []approvalRow{{"item_translation", "platform_owner_own_edit", "in_app_save_and_approve", f.staff}}
	if got := f.approvals(draft.ID); !slices.Equal(got, want) {
		t.Errorf("approvals %+v, want %+v", got, want)
	}
	f.wantState("category", cat.ID, translation.StateApproved)
}

func TestApproveOwnRefusedWithAnotherEditor(t *testing.T) {
	f := newMigFx(t)
	if err := f.setApprover(f.a, "kn", translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
		t.Fatal(err)
	}
	s := itemSub(f.item[f.a])
	row := f.draft(f.a, f.user("internal"), s, nil, dosaKN)
	row = f.draft(f.a, f.staff, s, &row, crispKN)
	wantCode(t, "two editors", f.approveOwn(f.a, f.staff, seen(row)), "not_own_edit")
	theirs := f.draft(f.a, f.user("internal"), categorySub(f.cat[f.a]), nil, mealKN)
	wantCode(t, "another's text", f.approveOwn(f.a, f.staff, seen(theirs)), "not_own_edit")
	f.wantState("unchanged", row.ID, translation.StateDraft)
}

func TestApproveOwnRefusedInMenulyLanguage(t *testing.T) {
	f := newMigFx(t)
	row := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	wantCode(t, "a Menuly language", f.approveOwn(f.a, f.staff, seen(row)), "language_not_restaurant")
}

func TestBatchIsAtomic(t *testing.T) {
	f := newMigFx(t)
	good := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	empty := f.draft(f.a, f.staff, categorySub(f.cat[f.a]), nil, translation.Text{})
	wantFields(t, "one incomplete", f.check(f.a, f.staff, seen(good, empty)), map[string]string{"translations[1].name": "name_required"})
	f.wantState("the good one", good.ID, translation.StateDraft)

	wantCode(t, "an unknown ID", f.check(f.a, f.staff, append(seen(good), translation.Seen{ID: uuid.New()})), "not_found")
	wantFields(t, "twice", f.check(f.a, f.staff, seen(good, good)), map[string]string{"translations[1]": "duplicate"})
	wantFields(t, "none", f.check(f.a, f.staff, nil), map[string]string{"translations": "count"})
	wantFields(t, "too many", f.check(f.a, f.staff, make([]translation.Seen, 301)), map[string]string{"translations": "count"})
	err := f.team(f.a, f.staff, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Check(ctx, tx, f.a, f.staff, "hi", seen(good), now)
	})
	wantCode(t, "a Kannada row as Hindi", err, "not_found")
	f.wantState("still a draft", good.ID, translation.StateDraft)
}

// A batch locks in the order every other path follows, so it and a reorder or a
// move never hold what the other needs.
func TestBatchAndReorderDoNotDeadlock(t *testing.T) {
	f := newMigFx(t)
	cats := []uuid.UUID{f.cat[f.a], f.newCategory(f.a)}
	items := []uuid.UUID{f.item[f.a]}
	for range 5 {
		id, _ := f.newItem(f.a)
		items = append(items, id)
	}
	var rows []translation.Translation
	for _, id := range items {
		rows = append(rows, f.draft(f.a, f.staff, itemSub(id), nil, dosaKN))
	}
	for _, id := range cats {
		rows = append(rows, f.draft(f.a, f.staff, categorySub(id), nil, mealKN))
	}
	svc := &catalog.Service{Pool: f.d.Pools.Tenant}
	actor := catalog.Actor{UserID: f.owner}
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: f.owner, Role: "owner"})
	moved := items[0]
	for round := range 50 {
		f.exec(`UPDATE translations SET state = 'draft', checked_by = NULL, checked_at = NULL WHERE state = 'checked'`)
		var version int32
		var from uuid.UUID
		if err := f.d.Admin.QueryRow(ctx, `SELECT version, category_id FROM menu_items WHERE id = $1`, moved).Scan(&version, &from); err != nil {
			t.Fatal(err)
		}
		to := cats[0]
		if from == to {
			to = cats[1]
		}
		var order []uuid.UUID
		if err := f.d.Admin.QueryRow(ctx, `SELECT array_agg(id ORDER BY sort_order DESC, id DESC) FROM menu_items WHERE category_id = $1`, from).Scan(&order); err != nil {
			t.Fatal(err)
		}
		res := race(3, func(i int) error {
			switch i {
			case 0:
				return f.check(f.a, f.staff, seen(rows...))
			case 1:
				return svc.ReorderItems(ctx, f.a, from, actor, order)
			default:
				_, err := svc.MoveItem(ctx, f.a, moved, actor, to, version)
				return err
			}
		})
		for i, err := range res {
			var ae *apperr.Error
			// The move can leave the reorder with a stale list; nothing else fails.
			stale := i == 1 && errors.As(err, &ae) && ae.Code == "order_stale"
			if err != nil && !stale {
				t.Fatalf("round %d, goroutine %d: %v", round, i, err)
			}
		}
	}
}

// race runs n workers at once and returns their errors. Every goroutine
// reports, so a failure cannot hang the test.
func race(n int, work func(i int) error) []error {
	type result struct {
		who int
		err error
	}
	start := make(chan struct{})
	results := make(chan result, n)
	for i := range n {
		go func() {
			res := result{who: i, err: errors.New("the goroutine did not finish")}
			defer func() { results <- res }()
			<-start
			res.err = work(i)
		}()
	}
	close(start)
	out := make([]error, n)
	for range n {
		r := <-results
		out[r.who] = r.err
	}
	return out
}

// outdated approves text in Kannada, then changes the item's English and marks
// the row as Task 5 will.
func (f *migFx) outdated(rid uuid.UUID, text translation.Text, description string) translation.Translation {
	f.t.Helper()
	row := f.draft(rid, f.staff, itemSub(f.item[rid]), nil, text)
	if err := f.approve(rid, f.staff, seen(row)); err != nil {
		f.t.Fatal(err)
	}
	f.newEnglish(rid, f.item[rid], "Crispy Dosa", description, nil, "")
	f.exec(`UPDATE translations SET state = 'outdated' WHERE id = $1`, row.ID)
	return row
}

func (f *migFx) still(rid uuid.UUID, rows ...translation.Translation) []translation.Seen {
	f.t.Helper()
	out := seen(rows...)
	for i := range out {
		out[i].SourceSHA256 = f.sourceHash(rid, itemSub(f.item[rid]))
	}
	return out
}

// copyOf is the newest row of the item of rid.
func (f *migFx) newest(rid uuid.UUID) (id uuid.UUID, state, name string, editors []uuid.UUID) {
	f.t.Helper()
	if err := f.d.Admin.QueryRow(context.Background(),
		`SELECT id, state, name, editors FROM translations WHERE item_id = $1 AND state <> 'superseded' ORDER BY state = 'outdated', id DESC LIMIT 1`,
		f.item[rid]).Scan(&id, &state, &name, &editors); err != nil {
		f.t.Fatal(err)
	}
	return id, state, name, editors
}

func TestConfirmMenulyLanguageApproves(t *testing.T) {
	f := newMigFx(t)
	old := f.outdated(f.a, dosaKN, "")
	wantCode(t, "without the approval capability", f.confirm(f.a, f.staff, false, f.still(f.a, old)), "forbidden_capability")
	wantCode(t, "English seen is not current", f.confirm(f.a, f.staff, true, []translation.Seen{{ID: old.ID, SHA256: old.ContentSHA256}}), "source_changed")
	if err := f.confirm(f.a, f.staff, true, f.still(f.a, old)); err != nil {
		t.Fatal(err)
	}
	id, state, name, _ := f.newest(f.a)
	if id == old.ID || state != translation.StateApproved || name != dosaKN.Name {
		t.Errorf("copy %s %s %q", id, state, name)
	}
	f.wantState("old", old.ID, translation.StateSuperseded)
	want := []approvalRow{{"item_translation", "menuly_language_approver", "in_app_review", f.staff}}
	if got := f.approvals(id); !slices.Equal(got, want) {
		t.Errorf("approvals %+v", got)
	}
	wantCode(t, "confirm a current row", f.confirm(f.a, f.staff, true,
		[]translation.Seen{{ID: id, SHA256: f.contentHash(id), SourceSHA256: f.sourceHash(f.a, itemSub(f.item[f.a]))}}), "translation_state")
}

func (f *migFx) contentHash(id uuid.UUID) [32]byte {
	f.t.Helper()
	var raw []byte
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT content_sha256 FROM translations WHERE id = $1`, id).Scan(&raw); err != nil {
		f.t.Fatal(err)
	}
	return [32]byte(raw)
}

func TestConfirmRestaurantLanguageIsChecked(t *testing.T) {
	f := newMigFx(t)
	old := f.outdated(f.a, dosaKN, "")
	if err := f.setApprover(f.a, "kn", translation.ApproverMenuly, translation.ApproverRestaurant); err != nil {
		t.Fatal(err)
	}
	// No approval capability is needed: the restaurant approves.
	if err := f.confirm(f.a, f.staff, false, f.still(f.a, old)); err != nil {
		t.Fatal(err)
	}
	id, state, _, _ := f.newest(f.a)
	if state != translation.StateChecked || len(f.approvals(id)) != 0 {
		t.Errorf("copy %s", state)
	}
	f.wantState("the live row stays", old.ID, translation.StateOutdated)
	wantCode(t, "twice", f.confirm(f.a, f.staff, false, f.still(f.a, old)), "translation_open")
}

func TestConfirmWhenEnglishGainedDescription(t *testing.T) {
	f := newMigFx(t)
	old := f.outdated(f.a, dosaKN, "Thin and crisp")
	wantFields(t, "a new description", f.confirm(f.a, f.staff, true, f.still(f.a, old)),
		map[string]string{"translations[0].description": "description_required"})
	f.wantState("unchanged", old.ID, translation.StateOutdated)
	if n := f.rowsOf(f.a, ""); n != 1 {
		t.Errorf("%d rows", n)
	}
}

func TestConfirmKeepsEditors(t *testing.T) {
	f := newMigFx(t)
	old := f.outdated(f.a, dosaKN, "")
	confirmer := f.user("internal")
	if err := f.confirm(f.a, confirmer, true, f.still(f.a, old)); err != nil {
		t.Fatal(err)
	}
	if _, _, _, editors := f.newest(f.a); !slices.Equal(editors, []uuid.UUID{f.staff, confirmer}) {
		t.Errorf("editors %v", editors)
	}
}

func TestConfirmRacesLanguageChange(t *testing.T) {
	f := newMigFx(t)
	old := f.outdated(f.a, dosaKN, "")
	list := f.still(f.a, old)
	done := make(chan error, 1)
	err := f.acting(f.a, func(ctx context.Context, tx pgx.Tx) error {
		if err := translation.SetApprover(ctx, tx, f.a, f.owner, "kn", translation.ApproverMenuly, translation.ApproverRestaurant, now); err != nil {
			return err
		}
		go func() {
			err := errors.New("the goroutine did not finish")
			defer func() { done <- err }()
			err = f.confirm(f.a, f.staff, false, list)
		}()
		f.waitBlocked("%for share%", done)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("confirm after the change: %v", err)
	}
	if _, state, _, _ := f.newest(f.a); state != translation.StateChecked {
		t.Errorf("copy %s, want checked: the restaurant approves now", state)
	}
}

// An approved row whose English changed without the marking counts as outdated.
func TestConfirmStaleApproved(t *testing.T) {
	f := newMigFx(t)
	row := f.draft(f.a, f.staff, itemSub(f.item[f.a]), nil, dosaKN)
	if err := f.approve(f.a, f.staff, seen(row)); err != nil {
		t.Fatal(err)
	}
	f.newEnglish(f.a, f.item[f.a], "Crispy Dosa", "", nil, "")
	if live := f.sheet(f.a).Rows[1].Live; live == nil || live.State != translation.StateOutdated {
		t.Errorf("the sheet shows %+v", live)
	}
	if err := f.confirm(f.a, f.staff, true, f.still(f.a, row)); err != nil {
		t.Fatal(err)
	}
	f.wantState("old", row.ID, translation.StateSuperseded)
	want := "translation.state_changed approved>outdated"
	if got := f.events(row.ID); !slices.Contains(got, want) {
		t.Errorf("events %v, want %s", got, want)
	}
}

func TestLabelTranslatedOncePerRestaurant(t *testing.T) {
	f := newMigFx(t)
	second, _ := f.newItem(f.a)
	third, _ := f.newItem(f.a)
	f.addLabel(f.a, f.item[f.a], "Family pack")
	f.addLabel(f.a, second, "Family pack")
	f.addLabel(f.a, third, "family pack")
	var labels []string
	for _, r := range f.sheet(f.a).Rows {
		if r.SubjectType == translation.SubjectLabel {
			labels = append(labels, *r.Label)
		}
	}
	slices.SortFunc(labels, func(a, b string) int { return strings.Compare(a, b) })
	if !slices.Equal(labels, []string{"Family pack", "family pack"}) {
		t.Errorf("label rows %v", labels)
	}
	row := f.draft(f.a, f.staff, labelSub("Family pack"), nil, familyKN)
	if err := f.approve(f.a, f.staff, seen(row)); err != nil {
		t.Fatal(err)
	}
	// A label that went out of use can still be decided, not saved or checked.
	open := f.draft(f.a, f.staff, labelSub("family pack"), nil, familyKN)
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, third)
	wantCode(t, "check", f.check(f.a, f.staff, seen(open)), "not_found")
	if err := f.approve(f.a, f.staff, seen(open)); err != nil {
		t.Errorf("approve a label out of use: %v", err)
	}
}

// countingTx counts the statements run in a transaction.
type countingTx struct {
	pgx.Tx
	n *int
}

func (c countingTx) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	*c.n++
	return c.Tx.Query(ctx, sql, args...)
}

func (c countingTx) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	*c.n++
	return c.Tx.QueryRow(ctx, sql, args...)
}

func TestSheetQueryCount(t *testing.T) {
	f := newMigFx(t)
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode)
		SELECT gen_random_uuid(), $1, $2, n + 10, 'on_request' FROM generate_series(1, 300) n`, f.a, f.cat[f.a])
	f.exec(`INSERT INTO menu_item_revisions (id, restaurant_id, item_id, revision_no, name_en, content_sha256, created_by, state)
		SELECT gen_random_uuid(), restaurant_id, id, 1, 'Dish', decode(repeat('ab', 32), 'hex'), $2, 'approved' FROM menu_items
		WHERE restaurant_id = $1 AND approved_revision_id IS NULL`, f.a, f.owner)
	f.exec(`UPDATE menu_items i SET approved_revision_id = r.id FROM menu_item_revisions r WHERE r.item_id = i.id AND i.approved_revision_id IS NULL`)
	n := 0
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		sheet, err := translation.LoadSheet(ctx, countingTx{tx, &n}, f.a, "kn")
		if len(sheet.Rows) != 302 {
			t.Errorf("%d rows", len(sheet.Rows))
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 || n > 5 {
		t.Errorf("%d queries, want at most 5", n)
	}
}

func TestSheetOrderAndCounts(t *testing.T) {
	f := newMigFx(t)
	// A second category, placed first, with an item; an item without approved
	// English; a label.
	top := f.newCategory(f.a)
	f.exec(`UPDATE menu_categories SET sort_order = 0, name_en = 'Starters' WHERE id = $1`, top)
	soup, _ := f.newItem(f.a)
	f.exec(`UPDATE menu_items SET category_id = $1 WHERE id = $2`, top, soup)
	f.exec(`INSERT INTO menu_items (id, restaurant_id, category_id, sort_order, price_mode) VALUES ($1, $2, $3, 9, 'on_request')`, uuid.New(), f.a, top)
	f.addLabel(f.a, soup, "Family pack")

	row := f.draft(f.a, f.staff, itemSub(soup), nil, dosaKN)
	if err := f.approve(f.a, f.staff, seen(row)); err != nil {
		t.Fatal(err)
	}
	f.draft(f.a, f.staff, itemSub(soup), nil, crispKN)

	got := f.sheet(f.a)
	if got.Approver != translation.ApproverMenuly || got.WaitingForEnglish != 1 {
		t.Errorf("approver %s, waiting %d", got.Approver, got.WaitingForEnglish)
	}
	var order []string
	for _, r := range got.Rows {
		order = append(order, r.SubjectType+" "+r.Source.Name)
		if r.SourceSHA256 == (translation.Hash{}) {
			t.Errorf("%s has no source hash", r.Source.Name)
		}
	}
	want := []string{"category_name Starters", "item Masala Dosa", "category_name Mains", "item Masala Dosa", "price_label_custom Family pack"}
	if !slices.Equal(order, want) {
		t.Errorf("order %v", order)
	}
	soupRow := got.Rows[1]
	if *soupRow.SubjectID != soup || soupRow.Live == nil || soupRow.Live.State != translation.StateApproved ||
		soupRow.Open == nil || soupRow.Open.State != translation.StateDraft || soupRow.Open.Name != crispKN.Name {
		t.Errorf("soup %+v", soupRow)
	}
	if r := got.Rows[3]; r.Live != nil || r.Open != nil {
		t.Errorf("an untranslated item has %+v %+v", r.Live, r.Open)
	}
}
