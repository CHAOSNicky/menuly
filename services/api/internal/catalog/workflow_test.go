package catalog_test

// Tests of the draft save in the revision workflow (T8 Task 3): offers keyed on
// price entry IDs, a save on a locked revision, and the save after changes were
// requested. The workflow itself is tested in internal/content.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/catalog"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// entryIDs returns the IDs of the item's price entries in the order of their position.
func (e *env) entryIDs(item uuid.UUID) []uuid.UUID {
	e.t.Helper()
	rows, err := e.d.Admin.Query(context.Background(), `SELECT id FROM menu_item_price_entries WHERE item_id = $1 ORDER BY sort_order`, item)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) service() *catalog.Service { return &catalog.Service{Pool: e.d.Pools.Tenant} }

func (e *env) fieldsOf(err error) map[string]string {
	var ae *apperr.Error
	if errors.As(err, &ae) {
		return ae.Fields
	}
	return nil
}

// dosaContent is the content of dosa() as the service takes it.
func dosaContent() content.ItemContent {
	return content.ItemContent{NameEN: "Masala Dosa", DescriptionEN: "Crisp rice crêpe with a potato filling.", IngredientsEN: []string{"rice", "urad dal", "potato"},
		DietaryClass: "veg", AllergenState: "contains", AllergenCodes: []string{"milk", "gluten_cereals"}}
}

// saveDraft saves content into the item's open draft through the service, as the route does.
func (e *env) saveDraft(c *client, rest, item uuid.UUID, draft *content.Draft, in content.ItemContent) (content.Draft, error) {
	e.t.Helper()
	di := catalog.DraftInput{Content: in}
	if draft != nil {
		di.DraftID, di.Version = &draft.ID, draft.Version
	}
	return e.service().SaveItemDraft(context.Background(), rest, item, catalog.Actor{UserID: c.user}, di)
}

// openRevision reads the item's open revision as the service sees it.
func (e *env) openRevision(c *client, rest, item uuid.UUID) *content.Draft {
	e.t.Helper()
	var d *content.Draft
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: c.user})
	err := db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: rest, UserID: c.user}, func(tx pgx.Tx) error {
		var err error
		d, err = content.OpenDraft(ctx, tx, rest, item)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

// TestOfferFollowsEntryAfterReorder (Review Focus 5): an offer belongs to a price
// entry by its ID, so reordering the entries leaves it on its entry.
func TestOfferFollowsEntryAfterReorder(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	item, _ := e.item(owner, restA, cid) // prices: 7,000 (half) and 25,000 (family pack)
	entries := e.entryIDs(item)

	c := dosaContent()
	c.Offers = []content.Offer{{PriceEntryID: entries[0], AmountPaise: 6000}, {PriceEntryID: entries[1], AmountPaise: 20000}}
	from, to := time.Date(2026, 12, 25, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	c.OfferValidFrom, c.OfferValidTo = &from, &to
	d, err := e.saveDraft(owner, restA, item, e.openRevision(owner, restA, item), c)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Content.Offers) != 2 {
		t.Fatalf("saved offers %+v", d.Content.Offers)
	}

	// Reorder the price entries: the second entry first.
	var version int32
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT version FROM menu_items WHERE id = $1`, item).Scan(&version); err != nil {
		t.Fatal(err)
	}
	reordered := []catalog.PriceEntry{
		{ID: &entries[1], LabelCustom: "Family pack", AmountPaise: 25000},
		{ID: &entries[0], LabelCode: "half", AmountPaise: 7000},
	}
	if _, err := e.service().UpdatePrices(context.Background(), restA, item, catalog.Actor{UserID: owner.user}, "listed", reordered, version); err != nil {
		t.Fatal(err)
	}
	if got := e.entryIDs(item); !slices.Equal(got, []uuid.UUID{entries[1], entries[0]}) {
		t.Fatalf("entries after the reorder %v, want the second first", got)
	}
	open := e.openRevision(owner, restA, item)
	want := map[uuid.UUID]int64{entries[0]: 6000, entries[1]: 20000}
	for _, o := range open.Content.Offers {
		if want[o.PriceEntryID] != o.AmountPaise {
			t.Errorf("offer %+v after the reorder, want %v", o, want)
		}
	}
	if len(open.Content.Offers) != 2 || open.Content.OfferValidFrom == nil || !open.Content.OfferValidFrom.Equal(from) || open.SHA256 != d.SHA256 {
		t.Errorf("open draft after the reorder %+v", open)
	}
	// The menu read carries the same offers.
	m, err := e.service().Menu(context.Background(), restA, catalog.Actor{UserID: owner.user}, true)
	if err != nil {
		t.Fatal(err)
	}
	var seen int
	for _, cat := range m.Categories {
		for _, it := range cat.Items {
			if it.ID == item && it.Draft != nil {
				seen = len(it.Draft.Content.Offers)
			}
		}
	}
	if seen != 2 {
		t.Errorf("the menu read shows %d offers, want 2", seen)
	}
}

// TestOfferNotBelowPriceRefused (Review Focus 5): an offer is checked against the
// entry's current price at save; every error names the row the client sent, in
// the client's order, whatever the order of the entry IDs.
func TestOfferNotBelowPriceRefused(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	item, _ := e.item(owner, restA, cid)
	entries := e.entryIDs(item)
	other, _ := e.item(owner, restA, cid)
	foreign := e.entryIDs(other)[0]

	save := func(offers ...content.Offer) error {
		c := dosaContent()
		c.Offers = offers
		_, err := e.saveDraft(owner, restA, item, e.openRevision(owner, restA, item), c)
		return err
	}
	// Send the offers in the reverse of the entry ID order, the refused one first.
	low, high := entries[0], entries[1]
	if low.String() > high.String() {
		low, high = high, low
	}
	price := map[uuid.UUID]int64{entries[0]: 7000, entries[1]: 25000}
	err := save(content.Offer{PriceEntryID: high, AmountPaise: price[high]}, content.Offer{PriceEntryID: low, AmountPaise: price[low] - 1})
	if got := e.fieldsOf(err); len(got) != 1 || got["offers[0].amount_paise"] != "offer_not_below_price" {
		t.Errorf("an offer equal to the price, sent first: %v", err)
	}
	err = save(content.Offer{PriceEntryID: high, AmountPaise: price[high] - 1}, content.Offer{PriceEntryID: low, AmountPaise: price[low] + 1})
	if got := e.fieldsOf(err); len(got) != 1 || got["offers[1].amount_paise"] != "offer_not_below_price" {
		t.Errorf("an offer above the price, sent second: %v", err)
	}
	err = save(content.Offer{PriceEntryID: foreign, AmountPaise: 100})
	if got := e.fieldsOf(err); got["offers[0].price_entry_id"] != "offer_entry_unknown" {
		t.Errorf("an entry of another item: %v", err)
	}
	err = save(content.Offer{PriceEntryID: low, AmountPaise: 100}, content.Offer{PriceEntryID: low, AmountPaise: 200})
	if got := e.fieldsOf(err); got["offers[1].price_entry_id"] != "offer_duplicate" {
		t.Errorf("two offers on one entry: %v", err)
	}
	if err := save(content.Offer{PriceEntryID: high, AmountPaise: price[high] - 1}); err != nil {
		t.Errorf("an offer one paisa below the price: %v", err)
	}
	// Nothing of the refused saves was written.
	if open := e.openRevision(owner, restA, item); len(open.Content.Offers) != 1 || open.Content.Offers[0].PriceEntryID != high {
		t.Errorf("offers after the refused saves: %+v", open.Content.Offers)
	}

	// An item priced on request has no offers.
	var version int32
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT version FROM menu_items WHERE id = $1`, item).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if _, err := e.service().UpdatePrices(context.Background(), restA, item, catalog.Actor{UserID: owner.user}, "on_request", nil, version); err != nil {
		t.Fatal(err)
	}
	err = save(content.Offer{PriceEntryID: high, AmountPaise: 100})
	if got := e.fieldsOf(err); got["offers"] != "offers_not_allowed" {
		t.Errorf("an offer on a price-on-request item: %v", err)
	}
	// A new item has no entries to key an offer on.
	_, err = e.service().CreateItem(context.Background(), restA, catalog.Actor{UserID: owner.user}, catalog.ItemInput{CategoryID: cid, PriceMode: "listed",
		Prices: []catalog.PriceEntry{{AmountPaise: 5000}}, Content: func() content.ItemContent {
			c := dosaContent()
			c.Offers = []content.Offer{{PriceEntryID: uuid.New(), AmountPaise: 100}}
			return c
		}()})
	if got := e.fieldsOf(err); got["offers[0].price_entry_id"] != "offer_entry_unknown" {
		t.Errorf("an offer on a new item: %v", err)
	}
}

// moveOpen puts the item's open revision into state, through the workflow
// where it exists.
func (e *env) moveOpen(c *client, rest, item uuid.UUID, state string) *content.Draft {
	e.t.Helper()
	d := e.openRevision(c, rest, item)
	ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: c.user})
	err := db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: rest, UserID: c.user}, func(tx pgx.Tx) error {
		switch state {
		case content.StateAwaitingApproval, content.StateInternalReview:
			return content.Submit(ctx, tx, rest, d.ID, d.Version, state, time.Now())
		case content.StateChangesRequested:
			if err := content.Submit(ctx, tx, rest, d.ID, d.Version, content.StateAwaitingApproval, time.Now()); err != nil {
				return err
			}
			if err := content.LockForDecision(ctx, tx, rest, d.ID); err != nil {
				return err
			}
			return content.RequestChanges(ctx, tx, rest, d.ID, d.SHA256, content.Approver{UserID: c.user}, "Please add the portion size.", nil, time.Now())
		}
		return errors.New("unknown state " + state)
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return d
}

// TestSaveOnLockedRevisionConflicts (design note 5): a save on an item whose open
// revision is in internal review or awaiting approval is 409 revision_locked,
// through the route as through the service, and writes nothing.
func TestSaveOnLockedRevisionConflicts(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	for _, state := range []string{content.StateInternalReview, content.StateAwaitingApproval} {
		item, draft := e.item(owner, restA, cid)
		d := e.moveOpen(owner, restA, item, state)
		changed := dosa()
		changed["portion_en"] = "2 pieces"
		body := saveBody(draft, changed)
		expect(t, state, e.send(owner, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), body), http.StatusConflict, "revision_locked")
		c := dosaContent()
		c.PortionEN = "2 pieces"
		_, err := e.saveDraft(owner, restA, item, d, c)
		var ae *apperr.Error
		if !errors.As(err, &ae) || ae.Code != "revision_locked" || !errors.Is(err, content.ErrRevisionLocked) {
			t.Errorf("%s: service error %v", state, err)
		}
		// A save with bad offers on a locked revision is locked first, not invalid.
		c.Offers = []content.Offer{{PriceEntryID: uuid.New(), AmountPaise: 100}}
		_, err = e.saveDraft(owner, restA, item, d, c)
		if !errors.Is(err, content.ErrRevisionLocked) {
			t.Errorf("%s: a save with an unknown offer entry: %v, want revision_locked", state, err)
		}
		if got := e.revisions(item); len(got) != 1 || got[0].State != state || got[0].Version != 1 {
			t.Errorf("%s: revisions after the refused save %+v", state, got)
		}
	}
}

// TestRequestChangesThenRevise (design note 5): the save on an item whose open
// revision has changes requested makes revision n+1 from the saved content,
// based on the old one, which is discarded; the editors carry over.
func TestRequestChangesThenRevise(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	manager := e.restaurantUser(restA, "manager")
	item, draft := e.item(manager, restA, cid)
	first := e.moveOpen(owner, restA, item, content.StateChangesRequested)

	open := e.openRevision(manager, restA, item)
	if open.State != content.StateChangesRequested || open.ReviewComment != "Please add the portion size." || open.ID != first.ID {
		t.Fatalf("open revision %+v", open)
	}
	// The save names the changes_requested revision and its version, as for a draft.
	stale := saveBody(map[string]any{"revision_id": draft["revision_id"], "version": 99}, dosa())
	expect(t, "stale version", e.send(manager, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"), stale), http.StatusConflict, "version_conflict")
	if got := e.revisions(item); len(got) != 1 || got[0].State != "changes_requested" {
		t.Fatalf("a refused save changed the revisions: %+v", got)
	}

	changed := dosa()
	changed["portion_en"] = "2 pieces"
	rec := e.send(manager, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"),
		saveBody(map[string]any{"revision_id": open.ID, "version": float64(open.Version)}, changed))
	expect(t, "revise", rec, http.StatusOK, "")
	got := decode(t, rec)
	if got["revision_no"] != float64(2) || got["version"] != float64(1) || got["revision_id"] == open.ID.String() {
		t.Errorf("answer %v", got)
	}
	revs := e.revisions(item)
	if len(revs) != 2 || revs[0].State != "discarded" || revs[1].State != "draft" || revs[1].BasedOn == nil || *revs[1].BasedOn != revs[0].ID {
		t.Fatalf("revisions %+v", revs)
	}
	if !slices.Equal(revs[1].Editors, []uuid.UUID{manager.user}) {
		// manager created the draft and saved the revision: the owner only decided.
		t.Errorf("editors %v, want the manager once", revs[1].Editors)
	}
	// A second editor saves into the new draft; the earlier editor stays.
	rec = e.send(owner, http.MethodPost, appPath(restA, "/items/"+item.String()+"/revisions"),
		saveBody(got, func() map[string]any { c := dosa(); c["portion_en"] = "3 pieces"; return c }()))
	expect(t, "second editor", rec, http.StatusOK, "")
	if revs = e.revisions(item); !slices.Equal(revs[1].Editors, []uuid.UUID{manager.user, owner.user}) {
		t.Errorf("editors %v", revs[1].Editors)
	}
}

// TestApprovalRacesDraftSave (Review Focus 4): an approval of the item's
// awaiting revision and a save on the same item run together. The item lock
// serializes them: the approval always wins its revision, the item points at
// exactly one approved revision, and the save either lands on a new revision
// made from the approved one or gets a 409 (no draft yet, so a save without a
// draft ID conflicts with the open revision; one with its ID finds it locked
// or gone).
func TestApprovalRacesDraftSave(t *testing.T) {
	e := newEnv(t)
	menu := e.seedMenu(restA)
	cid := e.seedCategory(restA, menu, "Breakfast", 1)
	owner := e.restaurantUser(restA, "owner")
	manager := e.restaurantUser(restA, "manager")
	landed, refused := 0, 0
	for round := 0; round < 12; round++ {
		item, _ := e.item(manager, restA, cid)
		d := e.moveOpen(manager, restA, item, content.StateAwaitingApproval)
		type result struct {
			name string
			err  error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		var wg sync.WaitGroup
		run := func(name string, work func() error) {
			wg.Add(1)
			go func() {
				// The sentinel: the goroutine always reports, so a failure cannot hang the test.
				res := result{name: name, err: errors.New("the goroutine did not finish")}
				defer func() { results <- res; wg.Done() }()
				<-start
				res.err = work()
			}()
		}
		run("approve", func() error {
			ctx := audit.WithActor(context.Background(), audit.Actor{Kind: "restaurant", UserID: owner.user})
			return db.InRestaurantTx(ctx, e.d.Pools.Tenant, db.Scope{RestaurantID: restA, UserID: owner.user}, func(tx pgx.Tx) error {
				if err := content.LockForDecision(ctx, tx, restA, d.ID); err != nil {
					return err
				}
				_, err := content.Approve(ctx, tx, restA, content.ApproveInput{Revision: d.ID, SHA256: d.SHA256, Approver: content.Approver{UserID: owner.user, HasDietary: true},
					Capacity: content.CapacityRestaurantApprover, Channel: content.ChannelReview}, time.Now())
				return err
			})
		})
		run("save", func() error {
			c := dosaContent()
			c.PortionEN = "2 pieces"
			var draft *content.Draft // even rounds: a client that thinks there is no draft; odd rounds: one that names the revision
			if round%2 == 1 {
				draft = d
			}
			_, err := e.saveDraft(manager, restA, item, draft, c)
			return err
		})
		close(start)
		wg.Wait()
		close(results)
		var saveErr error
		for r := range results {
			switch r.name {
			case "approve":
				if r.err != nil {
					t.Errorf("round %d: the approval failed: %v", round, r.err)
				}
			case "save":
				saveErr = r.err
			}
		}
		revs := e.revisions(item)
		var ae *apperr.Error
		switch {
		case saveErr == nil:
			landed++
			if len(revs) != 2 || revs[0].State != "approved" || revs[1].State != "draft" || revs[1].BasedOn == nil || *revs[1].BasedOn != revs[0].ID {
				t.Errorf("round %d: the save landed but the revisions are %+v", round, revs)
			}
		case errors.As(saveErr, &ae) && ae.Kind == apperr.Conflict && (ae.Code == "version_conflict" || ae.Code == "revision_locked"):
			refused++
			if len(revs) != 1 || revs[0].State != "approved" {
				t.Errorf("round %d: the save was refused but the revisions are %+v", round, revs)
			}
		default:
			t.Errorf("round %d: the save failed with %v, want success or a 409", round, saveErr)
		}
		if n := e.count(`SELECT count(*) FROM menu_item_revisions WHERE item_id = $1 AND state = 'approved'`, item); n != 1 {
			t.Errorf("round %d: %d approved revisions", round, n)
		}
		if n := e.count(`SELECT count(*) FROM menu_items i JOIN menu_item_revisions r ON r.id = i.approved_revision_id WHERE i.id = $1 AND r.state = 'approved' AND r.id = $2`, item, d.ID); n != 1 {
			t.Errorf("round %d: the item does not point at the approved revision", round)
		}
	}
	t.Logf("saves that landed on a new revision: %d, refused with 409: %d", landed, refused)
}
