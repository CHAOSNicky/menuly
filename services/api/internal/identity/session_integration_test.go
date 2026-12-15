package identity_test

import (
	"context"
	"crypto/sha256"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

var t0 = time.Date(2027, 1, 1, 10, 0, 0, 0, time.UTC)

type fixture struct {
	d    *dbtest.DB
	s    *identity.Sessions
	now  time.Time
	user uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := dbtest.New(t)
	f := &fixture{d: d, now: t0, user: uuid.New()}
	f.s = &identity.Sessions{Now: func() time.Time { return f.now }}
	if _, err := d.Pools.Platform.Exec(context.Background(),
		`INSERT INTO users (id, email, full_name, kind) VALUES ($1, $2, 'Test User', 'restaurant')`,
		f.user, "owner@example.test"); err != nil {
		t.Fatal(err)
	}
	return f
}

// tx runs fn as app_tenant, the role the API uses.
func (f *fixture) tx(t *testing.T, fn func(tx pgx.Tx) error) {
	t.Helper()
	if err := db.InTx(context.Background(), f.d.Pools.Tenant, fn); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) create(t *testing.T, app identity.App) (string, identity.Session) {
	t.Helper()
	var raw string
	var s identity.Session
	f.tx(t, func(tx pgx.Tx) (err error) {
		raw, s, err = f.s.Create(context.Background(), tx, f.user, app, "desktop")
		return err
	})
	return raw, s
}

func (f *fixture) lookup(t *testing.T, raw string) (identity.Session, error) {
	t.Helper()
	// Look the token up under the app it was issued for.
	app := identity.AppRestaurant
	_ = f.d.Admin.QueryRow(context.Background(), `SELECT app FROM sessions WHERE token_hash = $1`, identity.HashToken(raw)).Scan(&app)
	return f.s.Lookup(context.Background(), f.d.Pools.Tenant, raw, app, f.now)
}

// mustLookup is lookup for a session that must be live.
func (f *fixture) mustLookup(t *testing.T, raw string) identity.Session {
	t.Helper()
	s, err := f.lookup(t, raw)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSessionLimitsFollowD100(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct {
		app       identity.App
		idle, abs time.Duration
	}{
		{identity.AppAdmin, 2 * time.Hour, 12 * time.Hour},
		{identity.AppRestaurant, 7 * 24 * time.Hour, 30 * 24 * time.Hour},
	} {
		raw, s := f.create(t, tc.app)
		got, err := f.lookup(t, raw)
		if err != nil {
			t.Fatal(err)
		}
		if !got.IdleExpiresAt.Equal(t0.Add(tc.idle)) || !got.AbsoluteExpiresAt.Equal(t0.Add(tc.abs)) {
			t.Errorf("%s: idle %v absolute %v", tc.app, got.IdleExpiresAt, got.AbsoluteExpiresAt)
		}
		if got.App != tc.app || got.MFAVerified || got.DeviceClass != "desktop" || got.ID != s.ID || got.UserID != f.user {
			t.Errorf("%s: %+v", tc.app, got)
		}
	}

	// A touched session's idle expiry moves, its absolute expiry never does.
	raw, _ := f.create(t, identity.AppAdmin)
	f.now = t0.Add(time.Hour)
	s := f.mustLookup(t, raw)
	if err := f.s.Touch(context.Background(), f.d.Pools.Tenant, s, f.now); err != nil {
		t.Fatal(err)
	}
	got := f.mustLookup(t, raw)
	if !got.IdleExpiresAt.Equal(f.now.Add(2*time.Hour)) || !got.AbsoluteExpiresAt.Equal(t0.Add(12*time.Hour)) {
		t.Errorf("after touch: idle %v absolute %v", got.IdleExpiresAt, got.AbsoluteExpiresAt)
	}
	// Near the end the idle expiry is capped by the absolute one.
	for _, at := range []time.Duration{2 * time.Hour, 3 * time.Hour, 4 * time.Hour, 5 * time.Hour, 6 * time.Hour, 7 * time.Hour,
		8 * time.Hour, 9 * time.Hour, 10 * time.Hour, 11*time.Hour + 30*time.Minute} {
		f.now = t0.Add(at)
		s, err := f.lookup(t, raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.Touch(context.Background(), f.d.Pools.Tenant, s, f.now); err != nil {
			t.Fatal(err)
		}
	}
	got = f.mustLookup(t, raw)
	if !got.IdleExpiresAt.Equal(t0.Add(12 * time.Hour)) {
		t.Errorf("idle not capped: %v", got.IdleExpiresAt)
	}
}

func TestTouchAtMostOncePerMinute(t *testing.T) {
	f := newFixture(t)
	raw, _ := f.create(t, identity.AppRestaurant)
	touch := func(at time.Duration) {
		f.now = t0.Add(at)
		s, err := f.lookup(t, raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.Touch(context.Background(), f.d.Pools.Tenant, s, f.now); err != nil {
			t.Fatal(err)
		}
	}
	touch(30 * time.Second) // within a minute of creation: no write
	if got := f.mustLookup(t, raw); !got.IdleExpiresAt.Equal(t0.Add(identity.AppSessionIdle)) {
		t.Errorf("touched within a minute: %v", got.IdleExpiresAt)
	}
	touch(61 * time.Second)
	if got := f.mustLookup(t, raw); !got.IdleExpiresAt.Equal(t0.Add(61*time.Second + identity.AppSessionIdle)) {
		t.Errorf("not touched after a minute: %v", got.IdleExpiresAt)
	}
	touch(90 * time.Second) // 29 s after the last touch: no write
	if got := f.mustLookup(t, raw); !got.IdleExpiresAt.Equal(t0.Add(61*time.Second + identity.AppSessionIdle)) {
		t.Errorf("touched twice in a minute: %v", got.IdleExpiresAt)
	}
}

func TestExpiredOrRevokedSessionIsGone(t *testing.T) {
	f := newFixture(t)
	if _, err := f.lookup(t, "no-such-token"); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("unknown: %v", err)
	}
	if _, err := f.lookup(t, ""); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("empty: %v", err)
	}

	raw, _ := f.create(t, identity.AppAdmin)
	f.now = t0.Add(2*time.Hour - time.Second)
	if _, err := f.lookup(t, raw); err != nil {
		t.Errorf("before idle expiry: %v", err)
	}
	f.now = t0.Add(2 * time.Hour)
	if _, err := f.lookup(t, raw); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("idle expired: %v", err)
	}

	// Absolute expiry holds even for a session kept alive.
	f.now = t0
	raw, _ = f.create(t, identity.AppAdmin)
	for h := time.Duration(1); h <= 11; h++ {
		f.now = t0.Add(h * time.Hour)
		s, err := f.lookup(t, raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.s.Touch(context.Background(), f.d.Pools.Tenant, s, f.now); err != nil {
			t.Fatal(err)
		}
	}
	f.now = t0.Add(12 * time.Hour)
	if _, err := f.lookup(t, raw); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("absolute expired: %v", err)
	}

	f.now = t0
	raw, s := f.create(t, identity.AppRestaurant)
	f.tx(t, func(tx pgx.Tx) error { return f.s.Revoke(context.Background(), tx, s.ID) })
	if _, err := f.lookup(t, raw); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("revoked: %v", err)
	}
	f.tx(t, func(tx pgx.Tx) error { return f.s.Revoke(context.Background(), tx, s.ID) }) // idempotent
}

func TestRotateRevokesOld(t *testing.T) {
	f := newFixture(t)
	oldRaw, old := f.create(t, identity.AppAdmin)
	f.now = t0.Add(time.Hour)
	var newRaw string
	var ns identity.Session
	f.tx(t, func(tx pgx.Tx) (err error) {
		newRaw, ns, err = f.s.Rotate(context.Background(), tx, old, true)
		return err
	})
	if newRaw == oldRaw || ns.ID == old.ID {
		t.Fatal("rotation reused the token or the ID")
	}
	if _, err := f.lookup(t, oldRaw); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("old session still valid: %v", err)
	}
	got, err := f.lookup(t, newRaw)
	if err != nil {
		t.Fatal(err)
	}
	if !got.MFAVerified || got.UserID != f.user || got.App != identity.AppAdmin || got.DeviceClass != "desktop" {
		t.Errorf("%+v", got)
	}
	// Rotation never extends the absolute lifetime.
	if !got.AbsoluteExpiresAt.Equal(old.AbsoluteExpiresAt) {
		t.Errorf("absolute moved: %v -> %v", old.AbsoluteExpiresAt, got.AbsoluteExpiresAt)
	}
	if identity.CSRFToken(testKeys(), got.ID) == identity.CSRFToken(testKeys(), old.ID) {
		t.Error("CSRF token survived rotation")
	}
}

func TestRevokeAllForUserKeepsExcept(t *testing.T) {
	f := newFixture(t)
	r1, s1 := f.create(t, identity.AppRestaurant)
	r2, _ := f.create(t, identity.AppRestaurant)
	r3, _ := f.create(t, identity.AppAdmin)
	other := uuid.New()
	if _, err := f.d.Pools.Platform.Exec(context.Background(),
		`INSERT INTO users (id, email, full_name, kind) VALUES ($1, 'other@example.test', 'Other', 'restaurant')`, other); err != nil {
		t.Fatal(err)
	}
	var ro string
	f.tx(t, func(tx pgx.Tx) (err error) {
		ro, _, err = f.s.Create(context.Background(), tx, other, identity.AppRestaurant, "mobile")
		return err
	})

	f.tx(t, func(tx pgx.Tx) error {
		_, err := f.s.RevokeAllForUser(context.Background(), tx, f.user, s1.ID)
		return err
	})
	if _, err := f.lookup(t, r1); err != nil {
		t.Errorf("kept session revoked: %v", err)
	}
	for name, raw := range map[string]string{"second": r2, "admin": r3} {
		if _, err := f.lookup(t, raw); !errors.Is(err, identity.ErrNoSession) {
			t.Errorf("%s session survived: %v", name, err)
		}
	}
	if _, err := f.lookup(t, ro); err != nil {
		t.Errorf("another user's session revoked: %v", err)
	}

	f.tx(t, func(tx pgx.Tx) error {
		_, err := f.s.RevokeAllForUser(context.Background(), tx, f.user, uuid.Nil)
		return err
	})
	if _, err := f.lookup(t, r1); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("nil except kept a session: %v", err)
	}
}

func TestTokenStoredHashed(t *testing.T) {
	f := newFixture(t)
	raw, s := f.create(t, identity.AppRestaurant)
	var stored []byte
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT token_hash FROM sessions WHERE id = $1`, s.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	want := sha256.Sum256([]byte(raw))
	if string(stored) != string(want[:]) || string(stored) == raw {
		t.Errorf("stored %x, want sha256 %x", stored, want)
	}
	var n int
	if err := f.d.Admin.QueryRow(context.Background(),
		`SELECT count(*) FROM sessions WHERE token_hash = convert_to($1, 'UTF8')`, raw).Scan(&n); err != nil || n != 0 {
		t.Errorf("raw token stored: n=%d err=%v", n, err)
	}
}

func testKeys() identity.Keys {
	return identity.DeriveKeys("CHANGE_ME_session_key_0123456789abcdef", "CHANGE_ME_totp_key_0123456789abcdefgh")
}

func TestLookupIsAppBound(t *testing.T) {
	f := newFixture(t)
	adminRaw, _ := f.create(t, identity.AppAdmin)
	appRaw, _ := f.create(t, identity.AppRestaurant)
	ctx := context.Background()
	if _, err := f.s.Lookup(ctx, f.d.Pools.Tenant, adminRaw, identity.AppAdmin, f.now); err != nil {
		t.Errorf("admin token under admin: %v", err)
	}
	if _, err := f.s.Lookup(ctx, f.d.Pools.Tenant, adminRaw, identity.AppRestaurant, f.now); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("admin token presented as app cookie: %v", err)
	}
	if _, err := f.s.Lookup(ctx, f.d.Pools.Tenant, appRaw, identity.AppAdmin, f.now); !errors.Is(err, identity.ErrNoSession) {
		t.Errorf("app token presented as admin cookie: %v", err)
	}
}

func TestRotateOfRevokedSessionFails(t *testing.T) {
	f := newFixture(t)
	_, old := f.create(t, identity.AppAdmin)
	f.tx(t, func(tx pgx.Tx) error { return f.s.Revoke(context.Background(), tx, old.ID) })
	err := db.InTx(context.Background(), f.d.Pools.Tenant, func(tx pgx.Tx) error {
		_, _, err := f.s.Rotate(context.Background(), tx, old, true)
		return err
	})
	if !errors.Is(err, identity.ErrNoSession) {
		t.Fatalf("got %v", err)
	}
	var n int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE user_id = $1`, f.user).Scan(&n); err != nil || n != 1 {
		t.Errorf("sessions: %d %v", n, err)
	}
}

func TestConcurrentRotateGivesOneSession(t *testing.T) {
	f := newFixture(t)
	_, old := f.create(t, identity.AppAdmin)
	const workers = 4
	var wg sync.WaitGroup
	errs := make([]error, workers)
	for i := range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = db.InTx(context.Background(), f.d.Pools.Tenant, func(tx pgx.Tx) error {
				_, _, err := f.s.Rotate(context.Background(), tx, old, true)
				return err
			})
		}()
	}
	wg.Wait()
	ok := 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case !errors.Is(err, identity.ErrNoSession):
			t.Errorf("unexpected: %v", err)
		}
	}
	var live int
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, f.user).Scan(&live); err != nil {
		t.Fatal(err)
	}
	if ok != 1 || live != 1 {
		t.Errorf("successes %d, live sessions %d", ok, live)
	}
}
