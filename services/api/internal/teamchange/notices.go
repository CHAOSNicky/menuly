package teamchange

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chaosnicky/menuly/services/api/internal/httpx"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/teamchange/store"
)

// NoticePageSize is how many notices one page holds.
const NoticePageSize = 20

// NoticeHandlers serves the Owner's list of the changes the team made. The
// access middleware has checked the restaurant and the capability.
type NoticeHandlers struct {
	Pool *pgxpool.Pool // app_tenant
}

type noticeJSON struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	SubjectType string    `json:"subject_type"`
	SubjectID   uuid.UUID `json:"subject_id"`
	// Name is the subject's as it is now; null for the menu or the restaurant
	// as a whole.
	Name   *string `json:"name"`
	Detail Detail  `json:"detail"`
	MadeAt string  `json:"made_at"`
	// Who asked, how and when; null for a change that needs no request.
	AskedBy  *string `json:"asked_by"`
	AskedVia *string `json:"asked_via"`
	AskedAt  *string `json:"asked_at"`
}

// List is GET …/notices: newest first, NoticePageSize to a page. The request's
// note is not shown.
func (h *NoticeHandlers) List(w http.ResponseWriter, r *http.Request) {
	p, ok := principal(w, r)
	if !ok {
		return
	}
	params := store.ListNoticesParams{RestaurantID: p.RestaurantID, PageSize: NoticePageSize + 1}
	if c := r.URL.Query().Get("cursor"); c != "" {
		at, id, err := httpx.DecodeCursor(c)
		if err != nil {
			httpx.BadRequest(w, r)
			return
		}
		params.HasCursor, params.CursorAt, params.CursorID = true, ts(at), id
	}
	var rows []store.ListNoticesRow
	err := db.InRestaurantTx(r.Context(), h.Pool, db.Scope{RestaurantID: p.RestaurantID, UserID: p.UserID},
		func(tx pgx.Tx) (err error) {
			rows, err = store.New(tx).ListNotices(r.Context(), params)
			return err
		})
	if err != nil {
		httpx.WriteError(w, r, fmt.Errorf("list notices: %w", err))
		return
	}
	var next *string
	if len(rows) > NoticePageSize {
		rows = rows[:NoticePageSize]
		last := rows[len(rows)-1]
		c := httpx.EncodeCursor(last.MadeAt.Time, last.ID)
		next = &c
	}
	out := make([]noticeJSON, 0, len(rows))
	for _, row := range rows {
		n, err := notice(row)
		if err != nil {
			httpx.WriteError(w, r, err)
			return
		}
		out = append(out, n)
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"notices": out, "next_cursor": next})
}

func notice(row store.ListNoticesRow) (noticeJSON, error) {
	at := func(t time.Time) string { return t.UTC().Format(time.RFC3339) }
	n := noticeJSON{ID: row.ID, Kind: row.Kind, SubjectType: row.SubjectType, SubjectID: row.SubjectID, MadeAt: at(row.MadeAt.Time)}
	if err := json.Unmarshal(row.Detail, &n.Detail); err != nil {
		return noticeJSON{}, fmt.Errorf("decode notice %s: %w", row.ID, err)
	}
	if row.Name != "" {
		n.Name = &row.Name
	}
	if row.AskedBy.Valid {
		asked := at(row.AskedAt.Time)
		n.AskedBy, n.AskedVia, n.AskedAt = &row.AskedBy.String, &row.AskedVia.String, &asked
	}
	return n, nil
}
