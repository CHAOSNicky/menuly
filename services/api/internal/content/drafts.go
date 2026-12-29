package content

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
)

// Provenance values (FR-4.8): who entered a field. A restaurant user's entry
// is restaurant_provided; an entry by an internal user, on a restaurant's
// behalf, is team_entered. Photos and extraction add their own values later.
const (
	ProvenanceTeam       = "team_entered"
	ProvenanceRestaurant = "restaurant_provided"
)

// ErrStale is returned by SaveDraft when the draft is no longer the open
// draft at the version the caller read: another save, or a state change, came
// first. Nothing was written.
var ErrStale = errors.New("content: the draft changed since it was read")

// Editor is the user who saves a draft: a restaurant user, or an internal
// user acting for the restaurant.
type Editor struct {
	UserID   uuid.UUID
	Internal bool
}

func (e Editor) provenance() string {
	if e.Internal {
		return ProvenanceTeam
	}
	return ProvenanceRestaurant
}

// Draft is an open revision of an item: its content, who entered each field,
// and everyone who saved it. SHA256 is the content hash approvals will
// reference (D-11).
type Draft struct {
	ID            uuid.UUID
	RevisionNo    int32
	Version       int32
	State         string // the open revision's state: draft, internal_review, awaiting_approval or changes_requested
	ReviewComment string // the comment of the last return or changes-requested decision; empty without one
	Content       ItemContent
	Provenance    map[string]string
	Editors       []uuid.UUID
	SHA256        [32]byte
	Confirmation  *Confirmation // who confirmed the diet details; nil when nobody did
	// EventID is the audit event of the save that made or changed this draft;
	// zero when it was read, or the save changed nothing.
	EventID uuid.UUID
}

// fieldOrder is the order of the fields in the item form, in events and in
// provenance lists; ChangedFields uses the same order.
var fieldOrder = []string{"name_en", "description_en", "ingredients_en", "portion_en", "dietary_class", "jain_friendly", "vegan",
	"allergen_state", "allergen_codes", "offers", "offer_valid_from", "offer_valid_to", "cook_minutes", "spice_level", "serves_min",
	"serves_max", "calories_kcal", "highlight", "pairs_with"}

// presentFields names the fields of c that hold a value, in form order. The
// name and the allergen state always do: not_provided is a state, not an
// absent field.
func presentFields(c ItemContent) []string {
	has := map[string]bool{
		"name_en": true, "description_en": c.DescriptionEN != "", "ingredients_en": len(c.IngredientsEN) > 0, "portion_en": c.PortionEN != "",
		"dietary_class": c.DietaryClass != "", "jain_friendly": c.JainFriendly, "vegan": c.Vegan, "allergen_state": true,
		"allergen_codes": len(c.AllergenCodes) > 0, "offers": len(c.Offers) > 0,
		"offer_valid_from": c.OfferValidFrom != nil, "offer_valid_to": c.OfferValidTo != nil,
		"cook_minutes": c.CookMinutes != 0, "spice_level": c.SpiceLevel != 0, "serves_min": c.ServesMin != 0,
		"serves_max": c.ServesMax != 0, "calories_kcal": c.CaloriesKcal != 0, "highlight": c.Highlight != "",
		"pairs_with": len(c.PairsWith) > 0,
	}
	var out []string
	for _, f := range fieldOrder {
		if has[f] {
			out = append(out, f)
		}
	}
	return out
}

func pgText(s string) pgtype.Text { return pgtype.Text{String: s, Valid: s != ""} }

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func pgTime(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func timeOf(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	u := t.Time.UTC()
	return &u
}

// storedContent is the content columns of a stored revision, as every query
// of this package selects them.
type storedContent struct {
	name                 string
	description, dietary pgtype.Text
	ingredients, codes   []string
	jain, vegan          bool
	allergenState        string
	portion              pgtype.Text
	validFrom, validTo   pgtype.Timestamptz
	offerEntries         []uuid.UUID
	offerAmounts         []int64
	cook, spice          pgtype.Int2
	servesMin, servesMax pgtype.Int2
	calories             pgtype.Int4
	highlight            pgtype.Text
	pairs                []uuid.UUID
}

// contentOf rebuilds the content of a stored revision.
func contentOf(r storedContent) ItemContent {
	offers := make([]Offer, 0, len(r.offerEntries))
	for i, id := range r.offerEntries {
		offers = append(offers, Offer{PriceEntryID: id, AmountPaise: r.offerAmounts[i]})
	}
	return ItemContent{NameEN: r.name, DescriptionEN: r.description.String, PortionEN: r.portion.String, IngredientsEN: nonNil(r.ingredients),
		DietaryClass: r.dietary.String, JainFriendly: r.jain, Vegan: r.vegan, AllergenState: r.allergenState, AllergenCodes: nonNil(r.codes),
		Offers: offers, OfferValidFrom: timeOf(r.validFrom), OfferValidTo: timeOf(r.validTo),
		CookMinutes: r.cook.Int16, SpiceLevel: r.spice.Int16, ServesMin: r.servesMin.Int16, ServesMax: r.servesMax.Int16,
		CaloriesKcal: r.calories.Int32, Highlight: r.highlight.String, PairsWith: nonNil(r.pairs)}
}

func pgInt2(n int16) pgtype.Int2 { return pgtype.Int2{Int16: n, Valid: n != 0} }

func pgInt4(n int32) pgtype.Int4 { return pgtype.Int4{Int32: n, Valid: n != 0} }

// writePairs stores the pairs of a draft in their order; with replace it
// deletes the draft's earlier rows first.
func writePairs(ctx context.Context, q *store.Queries, rid, revision uuid.UUID, pairs []uuid.UUID, replace bool) error {
	if replace {
		if err := q.DeleteRevisionPairs(ctx, store.DeleteRevisionPairsParams{RestaurantID: rid, RevisionID: revision}); err != nil {
			return fmt.Errorf("delete pairs: %w", err)
		}
	}
	for i, item := range pairs {
		if err := q.InsertRevisionPair(ctx, store.InsertRevisionPairParams{RestaurantID: rid, RevisionID: revision,
			Position: int16(i + 1), ItemID: item}); err != nil { //nolint:gosec // G115: at most MaxPairs.
			return fmt.Errorf("insert pair: %w", err)
		}
	}
	return nil
}

// writeOffers stores the offers of a draft; with replace it deletes the
// draft's earlier rows first (app_tenant cannot update them).
func writeOffers(ctx context.Context, q *store.Queries, rid, revision uuid.UUID, offers []Offer, replace bool) error {
	if replace {
		if err := q.DeleteRevisionOffers(ctx, store.DeleteRevisionOffersParams{RestaurantID: rid, RevisionID: revision}); err != nil {
			return fmt.Errorf("delete offers: %w", err)
		}
	}
	for _, o := range offers {
		if err := q.InsertRevisionOffer(ctx, store.InsertRevisionOfferParams{RestaurantID: rid, RevisionID: revision, PriceEntryID: o.PriceEntryID,
			OfferAmountPaise: o.AmountPaise}); err != nil {
			return fmt.Errorf("insert offer: %w", err)
		}
	}
	return nil
}

func hashBytes(c ItemContent) []byte {
	h := Hash(c)
	return h[:]
}

func toArray(b []byte) [32]byte {
	var a [32]byte
	copy(a[:], b)
	return a
}

func provenanceOf(raw []byte) (map[string]string, error) {
	p := map[string]string{}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, fmt.Errorf("read provenance: %w", err)
	}
	return p, nil
}

// CreateDraft makes the item's next revision, a draft, from content that has
// passed Validate. The caller holds the item row lock, so the revision number
// and the one-open-draft rule cannot race. basedOn is the item's approved
// revision, nil before the first approval. It records revision.created and
// revision.allergen_state_set; the actor of those events is the one in ctx.
func CreateDraft(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, e Editor, c ItemContent, basedOn *uuid.UUID, now time.Time) (Draft, error) {
	prov := make(map[string]string)
	for _, f := range presentFields(c) {
		prov[f] = e.provenance()
	}
	return insertRevision(ctx, tx, rid, item, e.UserID, []uuid.UUID{e.UserID}, prov, c, basedOn, now)
}

// insertRevision inserts a draft revision with its offers and records the
// events of its creation.
func insertRevision(ctx context.Context, tx pgx.Tx, rid, item, createdBy uuid.UUID, editors []uuid.UUID, prov map[string]string, c ItemContent,
	basedOn *uuid.UUID, now time.Time) (Draft, error) {
	q := store.New(tx)
	no, err := q.NextRevisionNo(ctx, store.NextRevisionNoParams{RestaurantID: rid, ItemID: item})
	if err != nil {
		return Draft{}, fmt.Errorf("next revision number: %w", err)
	}
	rawProv, err := json.Marshal(prov)
	if err != nil {
		return Draft{}, fmt.Errorf("encode provenance: %w", err)
	}
	var based uuid.NullUUID
	if basedOn != nil {
		based = uuid.NullUUID{UUID: *basedOn, Valid: true}
	}
	row, err := q.InsertDraft(ctx, store.InsertDraftParams{
		ID: ids.New(), RestaurantID: rid, ItemID: item, RevisionNo: no, BasedOnRevisionID: based,
		NameEn: c.NameEN, DescriptionEn: pgText(c.DescriptionEN), IngredientsEn: nonNil(c.IngredientsEN), DietaryClass: pgText(c.DietaryClass),
		JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState, AllergenCodes: nonNil(c.AllergenCodes),
		PortionEn: pgText(c.PortionEN), OfferValidFrom: pgTime(c.OfferValidFrom), OfferValidTo: pgTime(c.OfferValidTo),
		Provenance: rawProv, ContentSha256: hashBytes(c), CreatedBy: createdBy,
		Editors: editors, Now: pgtype.Timestamptz{Time: now, Valid: true},
		CookMinutes: pgInt2(c.CookMinutes), SpiceLevel: pgInt2(c.SpiceLevel), ServesMin: pgInt2(c.ServesMin),
		ServesMax: pgInt2(c.ServesMax), CaloriesKcal: pgInt4(c.CaloriesKcal), Highlight: pgText(c.Highlight),
	})
	if err != nil {
		return Draft{}, fmt.Errorf("insert draft: %w", err)
	}
	if err := writeOffers(ctx, q, rid, row.ID, c.Offers, false); err != nil {
		return Draft{}, err
	}
	if err := writePairs(ctx, q, rid, row.ID, c.PairsWith, false); err != nil {
		return Draft{}, err
	}
	var basedID any
	if basedOn != nil {
		basedID = basedOn.String()
	}
	present := presentFields(c)
	event, err := audit.Record(ctx, tx, audit.Event{Name: "revision.created", RestaurantID: rid, TargetType: "revision", TargetID: row.ID,
		Payload: map[string]any{"revision_no": no, "based_on_revision_id": basedID, "fields_present": present, "provenance": prov}})
	if err != nil {
		return Draft{}, err
	}
	if err := allergenEvent(ctx, tx, rid, row.ID, c); err != nil {
		return Draft{}, err
	}
	return Draft{ID: row.ID, RevisionNo: row.RevisionNo, Version: row.Version, State: StateDraft, Content: c, Provenance: prov,
		Editors: editors, SHA256: Hash(c), EventID: event}, nil
}

// ReviseDraft is the save on an item whose open revision from is
// changes_requested (design note 5), or waits for approval and is replaced by
// this save. The submitted revision stays as it was:
// ReviseDraft discards it and makes the item's next revision, a draft with the
// content c (which has passed Validate), based on from. The new draft's
// editors are those of from plus the editor, so neither the author of the
// rejected content nor a later editor can approve the new one on behalf or as
// an own edit. A field that c did not change keeps its provenance. The caller
// holds the item row lock; a revision that is not in from.State any more is
// ErrStale.
func ReviseDraft(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, e Editor, from Draft, c ItemContent, now time.Time) (Draft, error) {
	if err := moveRevision(ctx, tx, rid, from.ID, from.State, StateDiscarded); errors.Is(err, errRevisionState) {
		return Draft{}, ErrStale
	} else if err != nil {
		return Draft{}, err
	}
	editors := slices.Clone(from.Editors)
	if !slices.Contains(editors, e.UserID) {
		editors = append(editors, e.UserID)
	}
	changed := ChangedFields(from.Content, c)
	prov := make(map[string]string)
	for _, f := range presentFields(c) {
		if slices.Contains(changed, f) || from.Provenance[f] == "" {
			prov[f] = e.provenance()
		} else {
			prov[f] = from.Provenance[f]
		}
	}
	return insertRevision(ctx, tx, rid, item, e.UserID, editors, prov, c, &from.ID, now)
}

func allergenEvent(ctx context.Context, tx pgx.Tx, rid, revision uuid.UUID, c ItemContent) error {
	_, err := audit.Record(ctx, tx, audit.Event{Name: "revision.allergen_state_set", RestaurantID: rid, TargetType: "revision", TargetID: revision,
		Payload: map[string]any{"state": c.AllergenState, "codes_count": len(c.AllergenCodes)}})
	return err
}

// OpenDraft returns the item's open revision (a draft, in internal review,
// awaiting approval or with changes requested), or nil when it has none, and
// locks it until the transaction ends. The caller holds the item row lock.
func OpenDraft(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID) (*Draft, error) {
	row, err := store.New(tx).OpenDraftForUpdate(ctx, store.OpenDraftForUpdateParams{RestaurantID: rid, ItemID: item})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("load open draft: %w", err)
	}
	prov, err := provenanceOf(row.Provenance)
	if err != nil {
		return nil, err
	}
	return &Draft{ID: row.ID, RevisionNo: row.RevisionNo, Version: row.Version, State: row.State, ReviewComment: row.ReviewComment.String,
		Provenance: prov, Editors: row.Editors, SHA256: toArray(row.ContentSha256),
		Confirmation: confirmationOf(row.DietaryConfirmedBy, row.DietaryConfirmedAt, row.DietaryConfirmedVia, row.DietaryRecordedBy),
		Content: contentOf(storedContent{row.NameEn, row.DescriptionEn, row.DietaryClass, row.IngredientsEn, row.AllergenCodes, row.JainFriendly, row.Vegan,
			row.AllergenState, row.PortionEn, row.OfferValidFrom, row.OfferValidTo, row.OfferEntryIds, row.OfferAmounts,
			row.CookMinutes, row.SpiceLevel, row.ServesMin, row.ServesMax, row.CaloriesKcal, row.Highlight, row.PairItemIds})}, nil
}

// SaveDraft saves content that has passed Validate into the item's open draft
// draftID, which the caller has loaded with OpenDraft under the item lock. A
// save that changes nothing returns the draft as it is: no new version, no
// event. Otherwise the version goes up by one, the changed fields take the
// editor's provenance, the editor joins the draft's editors once, and the
// save records revision.saved (and revision.allergen_state_set when the state
// or the codes changed). Changed offers replace the draft's offer rows. A draft
// that is not at version, or not a draft any more, is ErrStale.
func SaveDraft(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, e Editor, cur Draft, c ItemContent) (Draft, error) {
	changed := ChangedFields(cur.Content, c)
	if len(changed) == 0 {
		if Hash(cur.Content) == cur.SHA256 {
			cur.EventID = uuid.Nil
			return cur, nil
		}
		// The release before this one saved the draft without its details: the
		// hash is written again, and covers what that release did not know.
		changed = staleFields(c)
	}
	prov := map[string]string{}
	for _, f := range presentFields(c) {
		switch {
		case slices.Contains(changed, f) || cur.Provenance[f] == "":
			prov[f] = e.provenance()
		default:
			prov[f] = cur.Provenance[f]
		}
	}
	rawProv, err := json.Marshal(prov)
	if err != nil {
		return Draft{}, fmt.Errorf("encode provenance: %w", err)
	}
	editors := slices.Clone(cur.Editors)
	if !slices.Contains(editors, e.UserID) {
		editors = append(editors, e.UserID)
	}
	q := store.New(tx)
	n, err := q.SaveDraft(ctx, store.SaveDraftParams{
		RestaurantID: rid, ID: cur.ID, Version: cur.Version,
		NameEn: c.NameEN, DescriptionEn: pgText(c.DescriptionEN), IngredientsEn: nonNil(c.IngredientsEN), DietaryClass: pgText(c.DietaryClass),
		JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState, AllergenCodes: nonNil(c.AllergenCodes),
		PortionEn: pgText(c.PortionEN), OfferValidFrom: pgTime(c.OfferValidFrom), OfferValidTo: pgTime(c.OfferValidTo),
		Provenance: rawProv, ContentSha256: hashBytes(c), Editors: editors,
		CookMinutes: pgInt2(c.CookMinutes), SpiceLevel: pgInt2(c.SpiceLevel), ServesMin: pgInt2(c.ServesMin),
		ServesMax: pgInt2(c.ServesMax), CaloriesKcal: pgInt4(c.CaloriesKcal), Highlight: pgText(c.Highlight),
	})
	if err != nil {
		return Draft{}, fmt.Errorf("save draft: %w", err)
	}
	if n != 1 {
		return Draft{}, ErrStale
	}
	if slices.Contains(changed, "offers") {
		if err := writeOffers(ctx, q, rid, cur.ID, c.Offers, true); err != nil {
			return Draft{}, err
		}
	}
	if slices.Contains(changed, "pairs_with") {
		if err := writePairs(ctx, q, rid, cur.ID, c.PairsWith, true); err != nil {
			return Draft{}, err
		}
	}
	next := Draft{ID: cur.ID, RevisionNo: cur.RevisionNo, Version: cur.Version + 1, State: StateDraft, ReviewComment: cur.ReviewComment, Content: c,
		Provenance: prov, Editors: editors, SHA256: Hash(c)}
	if next.EventID, err = audit.Record(ctx, tx, audit.Event{Name: "revision.saved", RestaurantID: rid, TargetType: "revision", TargetID: cur.ID,
		Payload: map[string]any{"save_seq": next.Version, "fields_changed": changed}}); err != nil {
		return Draft{}, err
	}
	if slices.Contains(changed, "allergen_state") || slices.Contains(changed, "allergen_codes") {
		if err := allergenEvent(ctx, tx, rid, cur.ID, c); err != nil {
			return Draft{}, err
		}
	}
	return next, nil
}

// staleFields names the details c holds, else its name: what a hash written
// again records as changed.
func staleFields(c ItemContent) []string {
	var out []string
	for _, f := range presentFields(c) {
		if slices.Contains(detailFields, f) {
			out = append(out, f)
		}
	}
	if len(out) == 0 {
		return []string{"name_en"}
	}
	return out
}

// detailFields are the fields of D-191.
var detailFields = []string{"cook_minutes", "spice_level", "serves_min", "serves_max", "calories_kcal", "highlight", "pairs_with"}

// OpenDrafts returns the open revision of every unarchived item of the
// restaurant, keyed by item, in one query: the menu read's fifth.
func OpenDrafts(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (map[uuid.UUID]Draft, error) {
	rows, err := store.New(tx).ListOpenDrafts(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("list open drafts: %w", err)
	}
	out := make(map[uuid.UUID]Draft, len(rows))
	for _, r := range rows {
		prov, err := provenanceOf(r.Provenance)
		if err != nil {
			return nil, err
		}
		out[r.ItemID] = Draft{ID: r.ID, RevisionNo: r.RevisionNo, Version: r.Version, State: r.State, ReviewComment: r.ReviewComment.String,
			Provenance: prov, SHA256: toArray(r.ContentSha256),
			Confirmation: confirmationOf(r.DietaryConfirmedBy, r.DietaryConfirmedAt, r.DietaryConfirmedVia, r.DietaryRecordedBy),
			Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan,
				r.AllergenState, r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
				r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}
	}
	return out, nil
}

// Approved is the approved revision of an item as the menu read gives it.
type Approved struct {
	ID         uuid.UUID
	RevisionNo int32
	Content    ItemContent
	SHA256     [32]byte
	// Confirmation says who confirmed the diet details; nil when nobody did.
	Confirmation *Confirmation
}

// ApprovedRevisions returns the approved revision of every unarchived item of
// the restaurant that has one, keyed by item, in one query: the menu read's sixth.
func ApprovedRevisions(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (map[uuid.UUID]Approved, error) {
	rows, err := store.New(tx).ListApprovedRevisions(ctx, rid)
	if err != nil {
		return nil, fmt.Errorf("list approved revisions: %w", err)
	}
	out := make(map[uuid.UUID]Approved, len(rows))
	for _, r := range rows {
		out[r.ItemID] = Approved{ID: r.ID, RevisionNo: r.RevisionNo, SHA256: toArray(r.ContentSha256),
			Confirmation: confirmationOf(r.DietaryConfirmedBy, r.DietaryConfirmedAt, r.DietaryConfirmedVia, r.DietaryRecordedBy),
			Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan,
				r.AllergenState, r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
				r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}
	}
	return out, nil
}

// RevisionsByID returns the revisions of rid with these IDs, keyed by their ID:
// those a version of the live menu holds.
func RevisionsByID(ctx context.Context, tx pgx.Tx, rid uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]Approved, error) {
	rows, err := store.New(tx).RevisionsByID(ctx, store.RevisionsByIDParams{RestaurantID: rid, Ids: ids})
	if err != nil {
		return nil, fmt.Errorf("list revisions: %w", err)
	}
	out := make(map[uuid.UUID]Approved, len(rows))
	for _, r := range rows {
		out[r.ID] = Approved{ID: r.ID, RevisionNo: r.RevisionNo, SHA256: toArray(r.ContentSha256),
			Confirmation: confirmationOf(r.DietaryConfirmedBy, r.DietaryConfirmedAt, r.DietaryConfirmedVia, r.DietaryRecordedBy),
			Content: contentOf(storedContent{r.NameEn, r.DescriptionEn, r.DietaryClass, r.IngredientsEn, r.AllergenCodes, r.JainFriendly, r.Vegan,
				r.AllergenState, r.PortionEn, r.OfferValidFrom, r.OfferValidTo, r.OfferEntryIds, r.OfferAmounts,
				r.CookMinutes, r.SpiceLevel, r.ServesMin, r.ServesMax, r.CaloriesKcal, r.Highlight, r.PairItemIds})}
	}
	return out, nil
}

// OffersNotShown reports why approved offers of the dish that have not ended are
// not shown to diners: an offer is not below its price (notBelow), or the price
// it is on is gone (gone).
func OffersNotShown(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, now time.Time) (notBelow, gone bool, err error) {
	row, err := store.New(tx).OffersNotShown(ctx, store.OffersNotShownParams{RestaurantID: rid, ItemID: item,
		Now: pgtype.Timestamptz{Time: now, Valid: true}})
	if err != nil {
		return false, false, fmt.Errorf("compare the offers with the prices: %w", err)
	}
	return row.NotBelowPrice, row.PriceGone, nil
}
