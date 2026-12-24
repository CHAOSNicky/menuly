package ordering

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/chaosnicky/menuly/services/api/internal/ordering/store"
	"github.com/chaosnicky/menuly/services/api/internal/platform/apperr"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

// Wrong PINs (D-170): after maxWrongPINs in a row by one person at one table,
// that person waits there.
const (
	maxWrongPINs = 5
	pinLockTime  = time.Minute
)

// pinOf is the 4-digit PIN of a waiting phone. It is worked out from the
// server's key, the phone's ID and its round, so no PIN is stored and a phone
// shows the same one after a reload.
func pinOf(key []byte, phone uuid.UUID, round int32) string {
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write(phone[:]) // a hash never fails to write
	var r [4]byte
	binary.BigEndian.PutUint32(r[:], uint32(round)) //nolint:gosec // G115: a round is positive and small.
	_, _ = mac.Write(r[:])
	return fmt.Sprintf("%04d", binary.BigEndian.Uint64(mac.Sum(nil)[:8])%10000)
}

// assignRound raises the phone's round until its PIN differs from the other
// waiting phones of the table and from its own previous one.
func (st *tableState) assignRound(p *phone) {
	used := map[string]bool{}
	for _, other := range st.phones {
		if other != p && other.row.State == phoneWaiting {
			used[pinOf(st.pinKey, other.row.ID, other.row.PinRound)] = true
		}
	}
	if p.row.PinRound > 0 {
		used[pinOf(st.pinKey, p.row.ID, p.row.PinRound)] = true
	}
	for {
		p.row.PinRound++
		if !used[pinOf(st.pinKey, p.row.ID, p.row.PinRound)] {
			return
		}
	}
}

// phoneWithPIN is the waiting phone of the table that shows pin.
func (st *tableState) phoneWithPIN(pin string) *phone {
	var found *phone
	for _, p := range st.phones {
		if p.row.State == phoneWaiting && subtle.ConstantTimeCompare([]byte(pinOf(st.pinKey, p.row.ID, p.row.PinRound)), []byte(pin)) == 1 {
			found = p
		}
	}
	return found
}

// PhoneResult is what staff learn when a PIN lets a phone in.
type PhoneResult struct {
	PhoneID uuid.UUID `json:"phone_id"`
	IsMain  bool      `json:"is_main"`
}

func pinLocked(until time.Time) error {
	return &apperr.Error{Kind: apperr.TooMany, Code: "pin_locked", Message: "Too many wrong PINs. Wait a minute, or ask a colleague.",
		Fields: map[string]string{"retry_at": until.UTC().Format(time.RFC3339)}}
}

// EnterPIN lets in the phone of the table that shows pin, and opens the
// table's visit. A wrong PIN is counted even though the request fails.
func (s *Service) EnterPIN(ctx context.Context, scope db.Scope, tableID uuid.UUID, pin string) (PhoneResult, error) {
	var out PhoneResult
	var refused error // answered after the transaction, which keeps the count
	err := db.InRestaurantTx(ctx, s.Pool, scope, func(tx pgx.Tx) error {
		rid := scope.RestaurantID
		return s.atTable(ctx, tx, rid, tableID, func(st *tableState, table store.LockTableRow, now time.Time) error {
			q := store.New(tx)
			tries, err := q.PinTries(ctx, store.PinTriesParams{RestaurantID: rid, TableID: tableID, UserID: scope.UserID})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("load the wrong PINs: %w", err)
			}
			if tries.LockedUntil.Valid && now.Before(tries.LockedUntil.Time) {
				refused = pinLocked(tries.LockedUntil.Time)
				return nil
			}
			p := st.phoneWithPIN(pin)
			if p == nil {
				refused, err = st.wrongPIN(ctx, scope.UserID, table.Label, tries.WrongCount, now)
				return err
			}
			if err := q.ClearTries(ctx, store.ClearTriesParams{RestaurantID: rid, TableID: tableID, UserID: scope.UserID}); err != nil {
				return fmt.Errorf("reset the wrong PINs: %w", err)
			}
			if err := st.openVisit(ctx, scope.UserID, now); err != nil {
				return err
			}
			// A PIN sends the order to the kitchen, whatever the route (doc 04 §5.12).
			if err := st.connect(ctx, p, uuid.NullUUID{UUID: scope.UserID, Valid: true}, lineInKitchen, "pin", now); err != nil {
				return err
			}
			out = PhoneResult{PhoneID: p.row.ID, IsMain: st.visit.MainPhoneID.UUID == p.row.ID}
			return nil
		})
	})
	if err != nil {
		return PhoneResult{}, err
	}
	return out, refused
}

// wrongPIN counts a wrong PIN and returns the answer to give.
func (st *tableState) wrongPIN(ctx context.Context, user uuid.UUID, label string, before int32, now time.Time) (error, error) { //nolint:revive // the answer first, then the failure
	save := store.SaveTriesParams{RestaurantID: st.rid, TableID: st.tableID, UserID: user, WrongCount: before + 1}
	var answer error
	if save.WrongCount >= maxWrongPINs {
		until := now.Add(pinLockTime)
		save.WrongCount, save.LockedUntil = 0, pgtype.Timestamptz{Time: until, Valid: true}
		if _, err := record(ctx, st.tx, st.rid, "table_pin.locked", "dining_table", st.tableID,
			map[string]any{"table_id": st.tableID}); err != nil {
			return nil, err
		}
		answer = pinLocked(until)
	} else {
		answer = &apperr.Error{Kind: apperr.Validation, Code: "pin_wrong", Message: "This PIN is not for " + label + ".",
			Fields: map[string]string{"tries_left": strconv.Itoa(int(maxWrongPINs - save.WrongCount))}}
	}
	if err := st.q.SaveTries(ctx, save); err != nil {
		return nil, fmt.Errorf("count the wrong PIN: %w", err)
	}
	return answer, nil
}
