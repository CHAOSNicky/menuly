package content

// The dishes of an earlier version of the live menu, their text and photo
// stored again as new approved versions (D-197). Old versions stay as they are.

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/content/store"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
)

// RestoredDish is a dish as a version of the live menu has it.
type RestoredDish struct {
	Item, Revision uuid.UUID
	Photo          uuid.NullUUID
}

// RestoreDishes makes the approved text and photo of the dishes those of a
// version, as new approved versions by a on the request of pass. A dish whose
// content and photo already are the version's gets nothing new. requests are the
// locked review requests of the dishes; the caller holds the restaurant row and
// the dishes, none of them archived.
func RestoreDishes(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass,
	dishes []RestoredDish, requests []uuid.UUID, now time.Time,
) error {
	q := store.New(tx)
	items := make([]uuid.UUID, len(dishes))
	for i, d := range dishes {
		items[i] = d.Item
	}
	rows, err := q.ApprovedPointers(ctx, store.ApprovedPointersParams{RestaurantID: rid, Ids: items})
	if err != nil {
		return fmt.Errorf("read the approved versions: %w", err)
	}
	pointers := make(map[uuid.UUID]store.ApprovedPointersRow, len(rows))
	for _, r := range rows {
		pointers[r.ID] = r
	}
	if err := restoreTexts(ctx, tx, q, rid, a, pass, dishes, pointers, requests, now); err != nil {
		return err
	}
	return restorePhotos(ctx, tx, q, rid, a, pass, dishes, pointers, requests, now)
}

func restoreTexts(ctx context.Context, tx pgx.Tx, q *store.Queries, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass,
	dishes []RestoredDish, pointers map[uuid.UUID]store.ApprovedPointersRow, requests []uuid.UUID, now time.Time,
) error {
	var changed []RestoredDish
	var ids []uuid.UUID
	for _, d := range dishes {
		if cur := pointers[d.Item].ApprovedRevisionID; cur.UUID != d.Revision {
			changed = append(changed, d)
			ids = append(ids, d.Revision)
			if cur.Valid {
				ids = append(ids, cur.UUID)
			}
		}
	}
	if len(changed) == 0 {
		return nil
	}
	revisions, err := RevisionsByID(ctx, tx, rid, ids)
	if err != nil {
		return err
	}
	rows, err := q.RevisionProvenances(ctx, store.RevisionProvenancesParams{RestaurantID: rid, Ids: ids})
	if err != nil {
		return fmt.Errorf("read the provenance: %w", err)
	}
	provenance := make(map[uuid.UUID][]byte, len(rows))
	for _, r := range rows {
		provenance[r.ID] = r.Provenance
	}
	for _, d := range changed {
		old, ok := revisions[d.Revision]
		if !ok {
			return fmt.Errorf("content: the version names a revision that is not there: %s", d.Revision)
		}
		var basedOn *uuid.UUID
		if cur := pointers[d.Item].ApprovedRevisionID; cur.Valid {
			has := revisions[cur.UUID]
			// A confirmation that the version has and today's lacks is brought back too.
			if len(ChangedFields(has.Content, old.Content)) == 0 && (old.Confirmation == nil || has.Confirmation != nil) {
				continue
			}
			basedOn = &cur.UUID
		}
		prov, err := provenanceOf(provenance[d.Revision])
		if err != nil {
			return err
		}
		if err := discardOpen(ctx, tx, rid, d.Item, requests, now); err != nil {
			return err
		}
		if err := approveAgain(ctx, tx, rid, a, pass, d.Item, old, prov, basedOn, now); err != nil {
			return err
		}
	}
	return nil
}

// discardOpen sets the dish's open version aside, with the requests that hold
// it: a dish has at most one, and offers and pairs are written on a draft only.
func discardOpen(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, requests []uuid.UUID, now time.Time) error {
	open, err := OpenDraft(ctx, tx, rid, item)
	if err != nil || open == nil {
		return err
	}
	if err := SetAsideReplaced(ctx, tx, rid, open.ID, requests, now); err != nil {
		return err
	}
	return moveRevision(ctx, tx, rid, open.ID, open.State, StateDiscarded)
}

// approveAgain makes old the dish's approved version again. Its diet and
// allergen confirmation comes with its person and time: the restaurant
// confirmed exactly these details (D-117).
func approveAgain(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass, item uuid.UUID,
	old Approved, prov map[string]string, basedOn *uuid.UUID, now time.Time,
) error {
	draft, err := insertRevision(ctx, tx, rid, item, a.UserID, []uuid.UUID{a.UserID}, prov, old.Content, basedOn, now)
	if err != nil {
		return err
	}
	if err := SetConfirmation(ctx, tx, rid, draft.ID, old.Confirmation, false); err != nil {
		return err
	}
	// The roles that may roll back may also set the diet attributes, and these
	// were confirmed or shown before.
	_, err = Approve(ctx, tx, rid, ApproveInput{Revision: draft.ID, SHA256: draft.SHA256,
		Approver: Approver{UserID: a.UserID, Internal: true, HasDietary: true}, Capacity: CapacityOnRequest,
		Channel: ChannelSaveAndApprove, ChangeRequest: pass.Request}, now)
	return err
}

func restorePhotos(ctx context.Context, tx pgx.Tx, q *store.Queries, rid uuid.UUID, a teamchange.Actor, pass teamchange.Pass,
	dishes []RestoredDish, pointers map[uuid.UUID]store.ApprovedPointersRow, requests []uuid.UUID, now time.Time,
) error {
	var differ []RestoredDish
	var ids []uuid.UUID
	for _, d := range dishes {
		cur := pointers[d.Item].ApprovedPhotoVersionID
		if cur == d.Photo {
			continue
		}
		differ = append(differ, d)
		for _, v := range []uuid.NullUUID{cur, d.Photo} {
			if v.Valid {
				ids = append(ids, v.UUID)
			}
		}
	}
	if len(differ) == 0 {
		return nil
	}
	rows, err := q.PhotoVersionsByID(ctx, store.PhotoVersionsByIDParams{RestaurantID: rid, Ids: ids})
	if err != nil {
		return fmt.Errorf("read the photos: %w", err)
	}
	versions := make(map[uuid.UUID]store.PhotoVersionsByIDRow, len(rows))
	for _, r := range rows {
		versions[r.ID] = r
	}
	var changes []PhotoChange
	var targets []uuid.NullUUID
	var items []uuid.UUID
	for _, d := range differ {
		cur := pointers[d.Item].ApprovedPhotoVersionID
		if cur.Valid && d.Photo.Valid && bytes.Equal(versions[cur.UUID].ContentSha256, versions[d.Photo.UUID].ContentSha256) {
			continue // the same picture
		}
		change := PhotoChange{Item: d.Item}
		if d.Photo.Valid {
			v := versions[d.Photo.UUID]
			file := v.SourceAssetID
			if v.EditedAssetID.Valid {
				file, change.Original = v.EditedAssetID.UUID, &v.SourceAssetID
			}
			change.Asset = &file
		}
		changes, targets, items = append(changes, change), append(targets, d.Photo), append(items, d.Item)
	}
	if len(changes) == 0 {
		return nil
	}
	current, err := lockDishPhotos(ctx, q, rid, items)
	if err != nil {
		return err
	}
	if err := supersedePhotos(ctx, tx, rid, PhotoApproved, changes, current, requests, now); err != nil {
		return err
	}
	numbers, err := q.LastPhotoNumbers(ctx, store.LastPhotoNumbersParams{RestaurantID: rid, ItemIds: items})
	if err != nil {
		return fmt.Errorf("read photo numbers: %w", err)
	}
	last := make(map[uuid.UUID]int32, len(numbers))
	for _, r := range numbers {
		last[r.ItemID] = r.LastNo
	}
	for i, c := range changes {
		// Told once, with the whole restore.
		w := photoWriter{tx: tx, q: q, pass: pass.Quiet(), rid: rid, actor: a, state: PhotoApproved, now: now}
		if c.Asset == nil {
			if err := w.remove(ctx, c.Item, current[c.Item]); err != nil {
				return err
			}
			continue
		}
		v := versions[targets[i].UUID]
		w.source = v.Source
		if err := json.Unmarshal(v.IntegrityChecklist, &w.checklist); err != nil {
			return fmt.Errorf("read the checklist: %w", err)
		}
		if err := w.add(ctx, c, last[c.Item]+1, toArray(v.ContentSha256)); err != nil {
			return err
		}
	}
	return nil
}
