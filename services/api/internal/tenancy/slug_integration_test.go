package tenancy

import (
	"context"
	"errors"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

func sqlState(err error) string {
	var pe interface{ SQLState() string }
	if errors.As(err, &pe) {
		return pe.SQLState()
	}
	return ""
}

// insertRestaurant creates a restaurant the way the API will: a restaurant
// transaction for the new ID, as app_tenant.
func insertRestaurant(ctx context.Context, d *dbtest.DB, id uuid.UUID, slug string) error {
	err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: id}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, $2, 'Test Bistro')`, id, slug)
		return err
	})
	return slugError(err)
}

// renameRestaurant is the slug change of Task 4: retire the old slug and take
// the new one in one transaction.
func renameRestaurant(ctx context.Context, d *dbtest.DB, id uuid.UUID, from, to string) error {
	err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: id}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, $2)`, id, from); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE restaurants SET slug = $2, version = version + 1 WHERE id = $1`, id, to)
		return err
	})
	return slugError(err)
}

// TestReservedSlugsMatchDoc03 keeps the seeded words equal to the list of
// doc 03 §4 item 5.
func TestReservedSlugsMatchDoc03(t *testing.T) {
	d := dbtest.New(t)
	raw, err := os.ReadFile("../../../../docs/03-system-architecture.md")
	if err != nil {
		t.Fatal(err)
	}
	var line string
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "5. Slugs are checked against a reserved-word list") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("doc 03 §4 item 5 not found")
	}
	_, list, ok := strings.Cut(line, "Proposed list **[R]**:")
	if !ok {
		t.Fatal("the proposed list is not in item 5")
	}
	var want []string
	for _, m := range regexp.MustCompile("`([a-z0-9-]+)`").FindAllStringSubmatch(list, -1) {
		want = append(want, m[1])
	}
	rows, err := d.Admin.Query(context.Background(), `SELECT slug FROM reserved_slugs`)
	if err != nil {
		t.Fatal(err)
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(want)
	sort.Strings(got)
	if len(want) != 32 || strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("seeded %v\ndoc 03 %v (want 32 words)", got, want)
	}
	if !strings.Contains(strings.Join(got, ","), "staging") {
		t.Fatal("staging must be reserved (D-02)")
	}
}

func TestReservedSlugRefused(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	if err := insertRestaurant(ctx, d, uuid.New(), "staging"); !errors.Is(err, ErrSlugReserved) {
		t.Fatalf("insert staging: %v", err)
	}
	id := uuid.New()
	if err := insertRestaurant(ctx, d, id, "fresh-cafe"); err != nil {
		t.Fatal(err)
	}
	if err := renameRestaurant(ctx, d, id, "fresh-cafe", "login"); !errors.Is(err, ErrSlugReserved) {
		t.Fatalf("rename to login: %v", err)
	}
}

func TestRetiredSlugNeverReused(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	if err := insertRestaurant(ctx, d, a, "old-a"); err != nil {
		t.Fatal(err)
	}
	if err := insertRestaurant(ctx, d, b, "bistro-b"); err != nil {
		t.Fatal(err)
	}
	if err := renameRestaurant(ctx, d, a, "old-a", "new-a"); err != nil {
		t.Fatalf("A retires old-a: %v", err)
	}
	// Another restaurant is created with, or renamed to, the retired slug.
	if err := insertRestaurant(ctx, d, uuid.New(), "old-a"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("insert with a retired slug: %v", err)
	}
	if err := renameRestaurant(ctx, d, b, "bistro-b", "old-a"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("rename to a retired slug: %v", err)
	}
	// The restaurant that retired it cannot take it back either.
	if err := renameRestaurant(ctx, d, a, "new-a", "old-a"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("A back to old-a: %v", err)
	}
	// A current slug of another restaurant is taken, and a restaurant cannot
	// retire the slug another one holds.
	if err := insertRestaurant(ctx, d, uuid.New(), "new-a"); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("insert with a current slug: %v", err)
	}
	err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: b}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, 'new-a')`, b)
		return err
	})
	if err = slugError(err); !errors.Is(err, ErrSlugTaken) {
		t.Errorf("B retires A's current slug: %v", err)
	}
	// A restaurant transaction retires only the restaurant's own current
	// slug: never an unheld slug or a reserved word, which would make it the
	// restaurant's old slug for good (a certificate and a redirect).
	for _, s := range []string{"never-used", "www"} {
		err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: b}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO restaurant_slug_history (restaurant_id, slug) VALUES ($1, $2)`, b, s)
			return err
		})
		if err = slugError(err); !errors.Is(err, ErrSlugTaken) {
			t.Errorf("B retires %q, which it does not hold: %v", s, err)
		}
	}
	// Nothing changed for B.
	var slug string
	if err := d.Admin.QueryRow(ctx, `SELECT slug FROM restaurants WHERE id = $1`, b).Scan(&slug); err != nil || slug != "bistro-b" {
		t.Errorf("B's slug = %q, %v", slug, err)
	}
}

// Ten creates of one slug at once: one wins, the others get slug_taken.
// A rename to X racing the restaurant that holds X and retires it: B never
// ends up with X, and nothing but slug_taken fails (no deadlock, no 500).
func TestConcurrentSlugClaimsOneWins(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()

	var wg sync.WaitGroup
	errs := make(chan error, 10)
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- insertRestaurant(ctx, d, uuid.New(), "hot-slug")
		}()
	}
	wg.Wait()
	close(errs)
	wins, taken := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			wins++
		case errors.Is(err, ErrSlugTaken):
			taken++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if wins != 1 || taken != 9 {
		t.Fatalf("wins = %d, taken = %d; want 1 and 9", wins, taken)
	}

	for round := range 20 {
		a, b := uuid.New(), uuid.New()
		x := "race-x-" + uuid.NewString()[:8]
		if err := insertRestaurant(ctx, d, a, x); err != nil {
			t.Fatal(err)
		}
		if err := insertRestaurant(ctx, d, b, "race-b-"+uuid.NewString()[:8]); err != nil {
			t.Fatal(err)
		}
		var from string
		if err := d.Admin.QueryRow(ctx, `SELECT slug FROM restaurants WHERE id = $1`, b).Scan(&from); err != nil {
			t.Fatal(err)
		}
		var errA, errB error
		wg.Add(2)
		go func() { defer wg.Done(); errA = renameRestaurant(ctx, d, a, x, "race-y-"+uuid.NewString()[:8]) }()
		go func() { defer wg.Done(); errB = renameRestaurant(ctx, d, b, from, x) }()
		wg.Wait()
		if errA != nil {
			t.Errorf("round %d: A retires its own slug: %v", round, errA)
		}
		if !errors.Is(errB, ErrSlugTaken) {
			t.Errorf("round %d: B renames to X: %v; want slug_taken", round, errB)
		}
		var holders int
		if err := d.Admin.QueryRow(ctx, `SELECT count(*) FROM restaurants WHERE slug = $1`, x).Scan(&holders); err != nil || holders != 0 {
			t.Errorf("round %d: %d restaurants hold the retired slug (%v)", round, holders, err)
		}
	}
}

func TestSlugErrorMapping(t *testing.T) {
	if err := slugError(nil); err != nil {
		t.Fatal(err)
	}
	other := errors.New("other")
	if err := slugError(other); !errors.Is(err, other) {
		t.Fatalf("unrelated error changed: %v", err)
	}
	// Two restaurants that swap slugs at once take each other's slug locks;
	// the database ends one of them, which has a taken slug.
	if err := slugError(&pgconn.PgError{Code: "40P01"}); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("deadlock mapped to %v, want ErrSlugTaken", err)
	}
}

// app_tenant never changes status or dashboard_access (doc 05 §2): those
// belong to the trial and billing steps.
func TestTenantCannotUpdateStatus(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	id := uuid.New()
	if err := insertRestaurant(ctx, d, id, "plain-cafe"); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`UPDATE restaurants SET status = 'active'`,
		`UPDATE restaurants SET dashboard_access = 'none', dashboard_access_reason = 'churned'`,
		`UPDATE restaurants SET created_by = NULL`,
	} {
		err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: id}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, stmt)
			return err
		})
		if sqlState(err) != "42501" {
			t.Errorf("%s: SQLSTATE %q (err %v), want 42501", stmt, sqlState(err), err)
		}
	}
	// Nor can it insert them.
	err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: uuid.Nil}, func(pgx.Tx) error { return nil })
	if !errors.Is(err, db.ErrNoRestaurant) {
		t.Errorf("restaurant transaction without a restaurant: %v", err)
	}
	nid := uuid.New()
	err = db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: nid}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name, status) VALUES ($1, 'sneaky', 'x', 'active')`, nid)
		return err
	})
	if sqlState(err) != "42501" {
		t.Errorf("insert with a status: SQLSTATE %q (err %v), want 42501", sqlState(err), err)
	}
}

// A restaurant's profile is visible to its own transaction and to an internal
// user the access mode allows; never to another restaurant.
func TestProfilesIsolation(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	for id, slug := range map[uuid.UUID]string{a: "profile-a", b: "profile-b"} {
		if err := insertRestaurant(ctx, d, id, slug); err != nil {
			t.Fatal(err)
		}
		err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: id}, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `INSERT INTO restaurant_profiles (restaurant_id, pincode) VALUES ($1, '560001')`, id)
			return err
		})
		if err != nil {
			t.Fatalf("insert profile of %s: %v", slug, err)
		}
	}
	count := func(scope db.Scope) int {
		t.Helper()
		var n int
		err := db.InTenantTx(ctx, d.Pools.Tenant, scope, func(tx pgx.Tx) error {
			return tx.QueryRow(ctx, `SELECT count(*) FROM restaurant_profiles`).Scan(&n)
		})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(db.Scope{RestaurantID: b}); n != 1 {
		t.Errorf("B's transaction sees %d profiles, want 1", n)
	}
	// Writes to another restaurant's profile are refused or change nothing.
	err := db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: b}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO restaurant_profiles (restaurant_id) VALUES ($1)`, uuid.New())
		return err
	})
	if sqlState(err) != "42501" {
		t.Errorf("insert for another restaurant: SQLSTATE %q (err %v), want 42501 (RLS)", sqlState(err), err)
	}
	var tag int64
	err = db.InRestaurantTx(ctx, d.Pools.Tenant, db.Scope{RestaurantID: b}, func(tx pgx.Tx) error {
		ct, err := tx.Exec(ctx, `UPDATE restaurant_profiles SET city = 'Mysuru' WHERE restaurant_id = $1`, a)
		tag = ct.RowsAffected()
		return err
	})
	if err != nil || tag != 0 {
		t.Errorf("update of A's profile from B: rows %d, err %v", tag, err)
	}

	// An internal user: all restaurants, assigned only, and no mode.
	user := uuid.New()
	if _, err := d.Admin.Exec(ctx, `INSERT INTO users (id, email, full_name, password_hash, kind) VALUES ($1, $2, 'Test User', 'x', 'internal')`,
		user, user.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Admin.Exec(ctx, `INSERT INTO internal_restaurant_assignments (user_id, restaurant_id) VALUES ($1, $2)`, user, a); err != nil {
		t.Fatal(err)
	}
	if n := count(db.Scope{UserID: user, InternalAccess: db.InternalAccessAll}); n != 2 {
		t.Errorf("internal, all restaurants: %d profiles, want 2", n)
	}
	if n := count(db.Scope{UserID: user, InternalAccess: db.InternalAccessAssigned}); n != 1 {
		t.Errorf("internal, assigned only: %d profiles, want 1", n)
	}
	if n := count(db.Scope{UserID: user}); n != 0 {
		t.Errorf("a user without an access mode sees %d profiles, want 0", n)
	}
}

func TestProfileColumnLimits(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	id := uuid.New()
	if err := insertRestaurant(ctx, d, id, "limits-cafe"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Admin.Exec(ctx, `INSERT INTO restaurant_profiles (restaurant_id) VALUES ($1)`, id); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, set string
		ok        bool
	}{
		{"mobile", `phone = '+919876543210'`, true},
		{"landline", `phone = '+915012345678'`, false},
		{"no country code", `whatsapp = '9876543210'`, false},
		{"pincode", `pincode = '560001'`, true},
		{"pincode with leading zero", `pincode = '060001'`, false},
		{"maps https", `maps_url = 'https://maps.example.test/x'`, true},
		{"maps http", `maps_url = 'http://maps.example.test/x'`, false},
		{"maps too long", `maps_url = 'https://' || repeat('a', 500)`, false},
		{"address too long", `address_line1 = repeat('a', 201)`, false},
		{"city too long", `city = repeat('a', 81)`, false},
		{"city empty is allowed", `city = ''`, true},
	} {
		_, err := d.Admin.Exec(ctx, `UPDATE restaurant_profiles SET `+tc.set+` WHERE restaurant_id = $1`, id)
		if tc.ok && err != nil {
			t.Errorf("%s: %v", tc.name, err)
		}
		if !tc.ok && sqlState(err) != "23514" {
			t.Errorf("%s: SQLSTATE %q (err %v), want 23514", tc.name, sqlState(err), err)
		}
	}
}
