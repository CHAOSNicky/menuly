package translation_test

// Tests of what an English change, an archive and publishing do with
// translations (D-17, D-18, D-111). They run against MENULY_TEST_DATABASE_URL
// and are skipped without it.

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
	"github.com/chaosnicky/menuly/services/api/internal/translation"
)

var localeText = map[string]translation.Text{
	"kn": dosaKN,
	"hi": {Name: "मसाला दोसा"},
	"ta": {Name: "மசாலா தோசை"},
}

func (f *migFx) draftIn(rid uuid.UUID, locale string, s translation.Subject) translation.Translation {
	f.t.Helper()
	out, err := f.save(rid, f.staff, f.input(rid, locale, s, nil, localeText[locale]))
	if err != nil {
		f.t.Fatalf("save %s %+v: %v", locale, s, err)
	}
	return out
}

func (f *migFx) checkedIn(rid uuid.UUID, locale string, s translation.Subject) translation.Translation {
	f.t.Helper()
	out := f.draftIn(rid, locale, s)
	err := f.team(rid, f.staff, func(ctx context.Context, tx pgx.Tx) error {
		return translation.Check(ctx, tx, rid, teamActor(f.staff), locale, seen(out), now)
	})
	if err != nil {
		f.t.Fatalf("check: %v", err)
	}
	out.State, out.Version = translation.StateChecked, out.Version+1
	return out
}

func (f *migFx) approvedIn(rid uuid.UUID, locale string, s translation.Subject) translation.Translation {
	f.t.Helper()
	out := f.draftIn(rid, locale, s)
	if err := f.approveLocale(rid, f.staff, locale, seen(out)); err != nil {
		f.t.Fatalf("approve: %v", err)
	}
	return out
}

// approvedAll approves a translation of s in the three languages.
func (f *migFx) approvedAll(rid uuid.UUID, s translation.Subject) []translation.Translation {
	f.t.Helper()
	var out []translation.Translation
	for _, locale := range translation.Locales {
		out = append(out, f.approvedIn(rid, locale, s))
	}
	return out
}

// seedSentRequest puts checked rows into a sent review request, as the send
// of a translation request does.
func (f *migFx) seedSentRequest(rid uuid.UUID, locale string, rows ...translation.Translation) uuid.UUID {
	f.t.Helper()
	req := uuid.New()
	f.exec(`INSERT INTO review_requests (id, restaurant_id, title, state, created_by, locale, sent_at, target_count, pending_count)
		VALUES ($1, $2, 'Menu', 'sent_to_owner', $3, $4, now(), $5, $5)`, req, rid, f.staff, locale, len(rows))
	for _, r := range rows {
		f.exec(`INSERT INTO review_targets (id, restaurant_id, review_request_id, target_type, target_id, target_content_sha256)
			SELECT $1, $2, $3, CASE WHEN subject_type = 'item' THEN 'item_translation' ELSE 'text_translation' END, id, content_sha256
			FROM translations WHERE id = $4`, uuid.New(), rid, req, r.ID)
		f.sendDirectly(r.ID)
	}
	return req
}

func (f *migFx) decisionOf(request, translationID uuid.UUID) (decision string) {
	f.t.Helper()
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT decision FROM review_targets WHERE review_request_id = $1 AND target_id = $2`,
		request, translationID).Scan(&decision); err != nil {
		f.t.Fatal(err)
	}
	return decision
}

func (f *migFx) wantRequest(what string, id uuid.UUID, state string, pending, archived int) {
	f.t.Helper()
	var gotState string
	var gotPending, gotArchived int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT state, pending_count, archived_count FROM review_requests WHERE id = $1`, id).
		Scan(&gotState, &gotPending, &gotArchived); err != nil {
		f.t.Fatal(err)
	}
	if gotState != state || gotPending != pending || gotArchived != archived {
		f.t.Errorf("%s: %s, %d pending, %d set aside; want %s, %d, %d", what, gotState, gotPending, gotArchived, state, pending, archived)
	}
}

func (f *migFx) ownerCtx() context.Context {
	return audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: f.owner, Role: "owner"})
}

// asOwner runs fn in a restaurant transaction of rid as the Owner.
func (f *migFx) asOwner(rid uuid.UUID, fn func(ctx context.Context, tx pgx.Tx) error) error {
	return db.InRestaurantTx(f.ownerCtx(), f.d.Pools.Tenant, db.Scope{RestaurantID: rid, UserID: f.owner},
		func(tx pgx.Tx) error { return fn(f.ownerCtx(), tx) })
}

func (f *migFx) catalogSvc() *catalog.Service {
	return &catalog.Service{Pool: f.d.Pools.Tenant, Live: &publishing.Service{}}
}

func (f *migFx) validContent(c content.ItemContent) content.ItemContent {
	f.t.Helper()
	out, err := content.Validate(c)
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// newDraft is a draft revision of item by the Owner.
func (f *migFx) newDraft(rid, item uuid.UUID, c content.ItemContent) content.Draft {
	f.t.Helper()
	var out content.Draft
	err := f.asOwner(rid, func(ctx context.Context, tx pgx.Tx) (err error) {
		out, err = content.CreateDraft(ctx, tx, rid, item, content.Editor{UserID: f.owner}, f.validContent(c), nil, now)
		return err
	})
	if err != nil {
		f.t.Fatalf("draft: %v", err)
	}
	return out
}

func (f *migFx) saveAndApprove(rid, item uuid.UUID, c content.ItemContent) {
	f.t.Helper()
	var approved *uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT approved_revision_id FROM menu_items WHERE id = $1`, item).Scan(&approved); err != nil {
		f.t.Fatal(err)
	}
	_, err := f.catalogSvc().SaveItem(f.ownerCtx(), rid, item, catalog.Actor{UserID: f.owner},
		catalog.DraftInput{ApprovedID: approved, Content: c, Confirmation: catalog.Confirmation{MayConfirm: true}})
	if err != nil {
		f.t.Fatalf("save and approve: %v", err)
	}
}

func (f *migFx) submitThenApprove(rid, item uuid.UUID, c content.ItemContent) {
	f.t.Helper()
	d := f.newDraft(rid, item, c)
	err := f.asOwner(rid, func(ctx context.Context, tx pgx.Tx) error {
		return content.Submit(ctx, tx, rid, d.ID, d.Version, content.StateAwaitingApproval, now)
	})
	if err != nil {
		f.t.Fatalf("submit: %v", err)
	}
	err = f.asOwner(rid, func(ctx context.Context, tx pgx.Tx) error {
		if err := content.LockForDecision(ctx, tx, rid, d.ID); err != nil {
			return err
		}
		_, err := content.Approve(ctx, tx, rid, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256,
			Approver: content.Approver{UserID: f.owner, HasDietary: true}, Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelReview}, now)
		return err
	})
	if err != nil {
		f.t.Fatalf("approve: %v", err)
	}
}

func (f *migFx) decideInRequest(rid, item uuid.UUID, c content.ItemContent) {
	f.t.Helper()
	d := f.newDraft(rid, item, c)
	var req content.ReviewRequest
	err := f.team(rid, f.staff, func(ctx context.Context, tx pgx.Tx) (err error) {
		if req, err = content.CreateReview(ctx, tx, rid, f.staff, "Menu", nil, []uuid.UUID{d.ID}); err != nil {
			return err
		}
		_, err = content.SendReview(ctx, tx, rid, req.ID, req.Version, now)
		return err
	})
	if err != nil {
		f.t.Fatalf("send: %v", err)
	}
	var target uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id FROM review_targets WHERE review_request_id = $1`, req.ID).Scan(&target); err != nil {
		f.t.Fatal(err)
	}
	err = f.asOwner(rid, func(ctx context.Context, tx pgx.Tx) error {
		_, err := content.DecideReview(ctx, tx, rid, req.ID, content.Approver{UserID: f.owner, HasDietary: true}, nil,
			[]content.Decision{{TargetID: target, Decision: content.DecisionApproved, SHA256: d.SHA256}}, now)
		return err
	})
	if err != nil {
		f.t.Fatalf("decide: %v", err)
	}
}

func TestEnglishChangeMarksOutdated(t *testing.T) {
	paths := map[string]func(f *migFx, rid, item uuid.UUID, c content.ItemContent){
		"save and approve": (*migFx).saveAndApprove,
		"approve":          (*migFx).submitThenApprove,
		"review decision":  (*migFx).decideInRequest,
	}
	for name, change := range paths {
		t.Run(name, func(t *testing.T) {
			f := newMigFx(t)
			item := f.item[f.a]
			other, _ := f.newItem(f.a)
			rows := f.approvedAll(f.a, itemSub(item))
			untouched := f.approvedIn(f.a, "kn", itemSub(other))

			change(f, f.a, item, content.ItemContent{NameEN: "Rava Dosa"})

			for _, r := range rows {
				f.wantState("the changed item", r.ID, translation.StateOutdated)
				if got := f.events(r.ID); got[len(got)-1] != "translation.marked_outdated >" {
					t.Errorf("events %v", got)
				}
			}
			f.wantState("another item", untouched.ID, translation.StateApproved)
			var named bool
			if err := f.d.Admin.QueryRow(context.Background(), `SELECT payload->>'source_revision_id' = (SELECT approved_revision_id::text FROM menu_items WHERE id = $2)
				FROM audit_logs WHERE event_name = 'translation.marked_outdated' AND target_id = $1`, rows[0].ID, item).Scan(&named); err != nil || !named {
				t.Errorf("the event names the new revision: %v, %v", named, err)
			}
		})
	}
}

// priced makes item a listed item with one price entry, in one transaction:
// the database checks the two together.
func (f *migFx) priced(rid, item, entry uuid.UUID) {
	f.t.Helper()
	ctx := context.Background()
	err := pgx.BeginFunc(ctx, f.d.Admin, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE menu_items SET price_mode = 'listed' WHERE id = $1`, item); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order) VALUES ($1, $2, $3, 10000, 1)`, entry, rid, item)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
}

func TestNonTextChangeKeepsApproved(t *testing.T) {
	tests := map[string]func(entry uuid.UUID) content.ItemContent{
		"offer": func(entry uuid.UUID) content.ItemContent {
			return content.ItemContent{NameEN: "Masala Dosa", Offers: []content.Offer{{PriceEntryID: entry, AmountPaise: 9000}}}
		},
		"allergen": func(uuid.UUID) content.ItemContent {
			return content.ItemContent{NameEN: "Masala Dosa", AllergenState: "contains", AllergenCodes: []string{"milk"}}
		},
		"dietary": func(uuid.UUID) content.ItemContent {
			return content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg"}
		},
	}
	for name, changed := range tests {
		t.Run(name, func(t *testing.T) {
			f := newMigFx(t)
			item, entry := f.item[f.a], uuid.New()
			f.priced(f.a, item, entry)
			rows := f.approvedAll(f.a, itemSub(item))
			f.saveAndApprove(f.a, item, changed(entry))
			for _, r := range rows {
				f.wantState("after the change", r.ID, translation.StateApproved)
			}
		})
	}
}

func TestDraftSaveDoesNotOutdate(t *testing.T) {
	f := newMigFx(t)
	rows := f.approvedAll(f.a, itemSub(f.item[f.a]))
	f.newDraft(f.a, f.item[f.a], content.ItemContent{NameEN: "Rava Dosa"})
	for _, r := range rows {
		f.wantState("a draft of the English", r.ID, translation.StateApproved)
	}
}

func TestRevertedEnglishStaysOutdated(t *testing.T) {
	f := newMigFx(t)
	row := f.approvedIn(f.a, "kn", itemSub(f.item[f.a]))
	f.saveAndApprove(f.a, f.item[f.a], content.ItemContent{NameEN: "Rava Dosa"})
	f.saveAndApprove(f.a, f.item[f.a], content.ItemContent{NameEN: "Masala Dosa"})
	f.wantState("English back to the earlier words", row.ID, translation.StateOutdated)
}

func TestEnglishChangeSetsPendingTargetAside(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	other, _ := f.newItem(f.a)
	waiting := f.checkedIn(f.a, "kn", itemSub(item))
	checked := f.checkedIn(f.a, "hi", itemSub(item))
	draft := f.draftIn(f.a, "ta", itemSub(item))
	also := f.checkedIn(f.a, "kn", itemSub(other))
	req := f.seedSentRequest(f.a, "kn", waiting, also)

	f.saveAndApprove(f.a, item, content.ItemContent{NameEN: "Rava Dosa"})

	f.wantState("the waiting row", waiting.ID, translation.StateDraft)
	f.wantState("a checked row", checked.ID, translation.StateDraft)
	f.wantState("a draft", draft.ID, translation.StateDraft)
	f.wantState("another item's", also.ID, translation.StateAwaitingApproval)
	if got := f.decisionOf(req, waiting.ID); got != "source_changed" {
		t.Errorf("decision %s", got)
	}
	f.wantRequest("one target left", req, "sent_to_owner", 1, 1)
	if got := f.events(waiting.ID); !slices.Contains(got, "translation.state_changed awaiting_approval>draft") {
		t.Errorf("events %v", got)
	}

	f.saveAndApprove(f.a, other, content.ItemContent{NameEN: "Set Dosa"})
	f.wantRequest("nothing left", req, "completed", 0, 2)
	if got := f.events(req); len(got) != 1 {
		t.Errorf("one review_request.closed, got %v", got)
	}
}

func TestCategoryRenameMarksOutdated(t *testing.T) {
	f := newMigFx(t)
	cat, other := f.cat[f.a], f.newCategory(f.a)
	approved := f.approvedIn(f.a, "kn", categorySub(cat))
	untouched := f.approvedIn(f.a, "kn", categorySub(other))
	waiting := f.checkedIn(f.a, "hi", categorySub(cat))
	req := f.seedSentRequest(f.a, "hi", waiting)

	if _, err := f.catalogSvc().RenameCategory(f.ownerCtx(), f.a, cat, catalog.Actor{UserID: f.owner}, "Starters", 1); err != nil {
		t.Fatal(err)
	}

	f.wantState("the renamed category", approved.ID, translation.StateOutdated)
	f.wantState("another category", untouched.ID, translation.StateApproved)
	f.wantState("the waiting row", waiting.ID, translation.StateDraft)
	if got := f.decisionOf(req, waiting.ID); got != "source_changed" {
		t.Errorf("decision %s", got)
	}
	f.wantRequest("nothing left", req, "completed", 0, 1)
}

func TestRenameToSameNameKeepsApproved(t *testing.T) {
	f := newMigFx(t)
	row := f.approvedIn(f.a, "kn", categorySub(f.cat[f.a]))
	if _, err := f.catalogSvc().RenameCategory(f.ownerCtx(), f.a, f.cat[f.a], catalog.Actor{UserID: f.owner}, "Mains", 1); err != nil {
		t.Fatal(err)
	}
	f.wantState("the same name", row.ID, translation.StateApproved)
}

func TestArchiveItemSetsTranslationTargetsAside(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	other, _ := f.newItem(f.a)
	gone := f.checkedIn(f.a, "kn", itemSub(item))
	stays := f.checkedIn(f.a, "kn", itemSub(other))
	req := f.seedSentRequest(f.a, "kn", gone, stays)

	if err := f.catalogSvc().ArchiveItem(f.ownerCtx(), f.a, item, catalog.Actor{UserID: f.owner}, 1); err != nil {
		t.Fatal(err)
	}
	if got := f.decisionOf(req, gone.ID); got != "item_archived" {
		t.Errorf("decision %s", got)
	}
	if got := f.decisionOf(req, stays.ID); got != "pending" {
		t.Errorf("the other target: %s", got)
	}
	f.wantRequest("one target left", req, "sent_to_owner", 1, 1)
}

func TestArchiveCategorySetsTranslationTargetsAside(t *testing.T) {
	f := newMigFx(t)
	empty := f.newCategory(f.a)
	waiting := f.checkedIn(f.a, "kn", categorySub(empty))
	req := f.seedSentRequest(f.a, "kn", waiting)

	if err := f.catalogSvc().ArchiveCategory(f.ownerCtx(), f.a, empty, catalog.Actor{UserID: f.owner}, 1); err != nil {
		t.Fatal(err)
	}
	if got := f.decisionOf(req, waiting.ID); got != "item_archived" {
		t.Errorf("decision %s", got)
	}
	f.wantRequest("nothing left", req, "completed", 0, 1)
}

func TestWithdrawAllowedWhileTranslationWaits(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	d := f.newDraft(f.a, item, content.ItemContent{NameEN: "Rava Dosa"})
	waiting := f.checkedIn(f.a, "kn", itemSub(item))
	req := f.seedSentRequest(f.a, "kn", waiting)

	err := f.asOwner(f.a, func(ctx context.Context, tx pgx.Tx) error {
		return content.Withdraw(ctx, tx, f.a, d.ID, content.Editor{UserID: f.owner})
	})
	if err != nil {
		t.Fatalf("withdraw: %v", err)
	}
	f.wantRequest("the translation request", req, "sent_to_owner", 1, 0)
}

// TestDecisionRefusedWhenATranslationRequestAppears: a request sent while a
// decision waits for the item cannot be locked any more (lock order), so the
// decision is tried again.
func TestDecisionRefusedWhenATranslationRequestAppears(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	d := f.newDraft(f.a, item, content.ItemContent{NameEN: "Rava Dosa"})
	waiting := f.checkedIn(f.a, "kn", itemSub(item))
	done := make(chan error, 1)
	err := f.tenant(f.a, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM menu_items WHERE id = $1 FOR UPDATE`, item); err != nil {
			return err
		}
		go func() {
			done <- f.asOwner(f.a, func(ctx context.Context, tx pgx.Tx) error {
				return content.LockForDecision(ctx, tx, f.a, d.ID)
			})
		}()
		f.waitBlocked("%from menu_items%for no key update%", done)
		f.seedSentRequest(f.a, "kn", waiting) // commits while the decision waits
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	wantCode(t, "a request sent meanwhile", <-done, "in_open_review")
}

func (f *migFx) publishable(rid uuid.UUID) []uuid.UUID {
	f.t.Helper()
	var out []uuid.UUID
	err := f.tenant(rid, func(ctx context.Context, tx pgx.Tx) error {
		rows, err := translation.Publishable(ctx, tx, rid)
		for _, r := range rows {
			out = append(out, r.ID)
		}
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	return out
}

func TestPublishable(t *testing.T) {
	f := newMigFx(t)
	item := f.item[f.a]
	newItem := func() uuid.UUID { id, _ := f.newItem(f.a); return id }
	archived, stale, outdated := newItem(), newItem(), newItem()
	f.addLabel(f.a, item, "Family pack")
	f.addLabel(f.a, archived, "Party pack")

	want := []uuid.UUID{
		f.approvedIn(f.a, "kn", itemSub(item)).ID,
		f.approvedIn(f.a, "hi", categorySub(f.cat[f.a])).ID,
		f.approvedIn(f.a, "kn", labelSub("Family pack")).ID,
	}
	f.draftIn(f.a, "ta", itemSub(item))
	f.checkedIn(f.a, "hi", itemSub(item))
	f.seedSentRequest(f.a, "kn", f.checkedIn(f.a, "kn", categorySub(f.cat[f.a])))
	// Every other state, and an archived category.
	discarded := f.draftIn(f.a, "ta", labelSub("Family pack")).ID
	f.exec(`UPDATE translations SET state = 'discarded' WHERE id = $1`, discarded)
	returned := f.checkedIn(f.a, "hi", labelSub("Family pack")).ID
	f.exec(`UPDATE translations SET state = 'awaiting_approval', submitted_at = now() WHERE id = $1`, returned)
	f.exec(`UPDATE translations SET state = 'changes_requested' WHERE id = $1`, returned)
	f.exec(`UPDATE translations SET state = 'superseded' WHERE id = $1`, f.approvedIn(f.a, "ta", categorySub(f.cat[f.a])).ID)
	gone := uuid.New()
	f.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Gone', 9)`, gone, f.a, f.menu[f.a])
	f.approvedIn(f.a, "kn", categorySub(gone))
	f.exec(`UPDATE menu_categories SET archived_at = now() WHERE id = $1`, gone)
	f.approvedIn(f.a, "kn", itemSub(archived))
	f.approvedIn(f.a, "kn", labelSub("Party pack")) // only the archived item has it
	f.approvedIn(f.a, "kn", itemSub(stale))
	f.approvedIn(f.a, "kn", itemSub(outdated))
	f.saveAndApprove(f.a, outdated, content.ItemContent{NameEN: "Rava Dosa"})
	f.newEnglish(f.a, stale, "Set Dosa", "", nil, "") // marks nothing, as the earlier release would
	f.exec(`UPDATE menu_items SET archived_at = now() WHERE id = $1`, archived)

	slices.SortFunc(want, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	if got := f.publishable(f.a); !slices.Equal(got, want) {
		t.Errorf("publishable %v, want %v", got, want)
	}
	if got := f.publishable(f.b); len(got) != 0 {
		t.Errorf("another restaurant: %v", got)
	}
}
