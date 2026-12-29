package catalog

// The confirmation of diet and allergen details apart from a Save (D-117): an
// Owner or Manager confirms in the app, or the team records a confirmation
// given by phone or WhatsApp, which the Owner is told.

import (
	"context"
	"encoding/hex"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/authz"
	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange"
	"github.com/chaosnicky/menuly/services/api/internal/tenancy"
)

// Recorded is a confirmation given outside the app, as the team writes it down.
type Recorded struct {
	By  uuid.UUID
	Via string
	At  time.Time
}

// WaitingDietary lists the approved versions whose details nobody confirmed.
func (s *Service) WaitingDietary(ctx context.Context, rid uuid.UUID, a Actor) ([]content.Waiting, error) {
	var out []content.Waiting
	err := db.InRestaurantTx(ctx, s.Pool, scope(rid, a), func(tx pgx.Tx) (err error) {
		out, err = content.WaitingDietary(ctx, tx, rid)
		return err
	})
	return out, err
}

// ConfirmDietary confirms the details of the versions seen, all or none. A team
// member records who confirmed, how and when (rec); a restaurant user confirms
// for themselves and rec is nil. It needs no change request: the record is its
// own proof, and the Owner is told. The answer a diner reads changes, so the
// live menu takes it.
func (s *Service) ConfirmDietary(ctx context.Context, rid uuid.UUID, a Actor, seen []content.Seen, rec *Recorded) error {
	return db.InRestaurantTx(ctx, s.Pool, scope(rid, a), func(tx pgx.Tx) error {
		// The restaurant first (lock order), as every change of the menu.
		if err := teamchange.Hold(ctx, tx, rid); err != nil {
			return err
		}
		now := s.now()
		conf := content.Confirmation{By: a.UserID, At: now, Via: content.ViaApp}
		if rec != nil {
			if !slices.Contains([]string{content.ViaPhone, content.ViaWhatsApp}, rec.Via) {
				return s.invalid(ctx, "revision", invalidField("confirmed_via", "confirmed_via_invalid"))
			}
			ok, err := tenancy.ActiveApprover(ctx, tx, rid, rec.By)
			if err != nil {
				return err
			}
			if !ok {
				return s.invalid(ctx, "revision", invalidField("confirmed_by", "confirmed_by_invalid"))
			}
			recorder := a.UserID
			conf = content.Confirmation{By: rec.By, At: rec.At.UTC(), Via: rec.Via, RecordedBy: &recorder}
		}
		actx := auditCtx(ctx, a)
		confirmed, err := content.ConfirmDietary(actx, tx, rid, seen, conf, now)
		if err != nil {
			return s.invalid(ctx, "revision", err)
		}
		live := livemenu.Change{Kind: livemenu.KindSave, Actor: a}
		for _, c := range confirmed {
			// A diet confirmation is told in onboarding too (teamchange.KindDietary).
			if err := s.tell(ctx, tx, teamchange.Pass{}, rid, a, teamchange.KindDietary, "item", c.Item, c.Event, changed("dietary")); err != nil {
				return err
			}
			live.EventID = c.Event
		}
		if len(confirmed) == 0 {
			return nil
		}
		return s.Live.Changed(actx, tx, rid, live, now)
	})
}

type waitingJSON struct {
	ItemID        uuid.UUID `json:"item_id"`
	Name          string    `json:"name"`
	RevisionID    uuid.UUID `json:"revision_id"`
	ContentSHA256 string    `json:"content_sha256"`
	DietaryClass  *string   `json:"dietary_class"`
	JainFriendly  bool      `json:"jain_friendly"`
	Vegan         bool      `json:"vegan"`
	AllergenState string    `json:"allergen_state"`
	AllergenCodes []string  `json:"allergen_codes"`
}

// WaitingDietary is GET …/dietary-confirmations.
func (h *Handlers) WaitingDietary(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	got, err := h.Service.WaitingDietary(r.Context(), rid, a)
	if err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	out := make([]waitingJSON, 0, len(got))
	for _, v := range got {
		c := content.ToItemContentJSON(v.Content)
		out = append(out, waitingJSON{ItemID: v.Item, Name: c.NameEN, RevisionID: v.Revision, ContentSHA256: fmt.Sprintf("%x", v.SHA256),
			DietaryClass: c.DietaryClass, JainFriendly: c.JainFriendly, Vegan: c.Vegan, AllergenState: c.AllergenState, AllergenCodes: c.AllergenCodes})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"waiting": out})
}

// maxConfirmBody holds content.MaxConfirmations versions of about 140 bytes.
const maxConfirmBody = 64 << 10

type seenJSON struct {
	RevisionID    uuid.UUID `json:"revision_id"`
	ContentSHA256 string    `json:"content_sha256"`
}

func seenOf(in []seenJSON) ([]content.Seen, bool) {
	out := make([]content.Seen, 0, len(in))
	for _, v := range in {
		var s content.Seen
		sha, err := hex.DecodeString(v.ContentSHA256)
		if err != nil || len(sha) != len(s.SHA256) {
			return nil, false
		}
		s.Revision = v.RevisionID
		copy(s.SHA256[:], sha)
		out = append(out, s)
	}
	return out, true
}

// ConfirmDietary is POST …/dietary-confirmations. In the admin group the body
// also names who confirmed, how and when.
func (h *Handlers) ConfirmDietary(w http.ResponseWriter, r *http.Request) {
	rid, a, ok := actor(w, r)
	if !ok {
		return
	}
	var versions []seenJSON
	var rec *Recorded
	if p, _ := authz.PrincipalFrom(r.Context()); p.Kind == "internal" {
		var in struct {
			Versions     []seenJSON `json:"versions"`
			ConfirmedBy  *uuid.UUID `json:"confirmed_by"`
			ConfirmedVia *string    `json:"confirmed_via"`
			ConfirmedAt  *time.Time `json:"confirmed_at"`
		}
		if err := httpx.DecodeJSONLimit(w, r, &in, maxConfirmBody); err != nil || in.ConfirmedBy == nil || in.ConfirmedVia == nil || in.ConfirmedAt == nil {
			httpx.BadRequest(w, r)
			return
		}
		versions, rec = in.Versions, &Recorded{By: *in.ConfirmedBy, Via: *in.ConfirmedVia, At: *in.ConfirmedAt}
	} else {
		var in struct {
			Versions []seenJSON `json:"versions"`
		}
		if err := httpx.DecodeJSONLimit(w, r, &in, maxConfirmBody); err != nil {
			httpx.BadRequest(w, r)
			return
		}
		versions = in.Versions
	}
	seen, ok := seenOf(versions)
	if !ok {
		httpx.BadRequest(w, r)
		return
	}
	if err := h.Service.ConfirmDietary(r.Context(), rid, a, seen, rec); err != nil {
		httpx.WriteError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
