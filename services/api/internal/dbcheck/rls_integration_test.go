package dbcheck

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// TestCheckRLS needs a disposable PostgreSQL database. It runs when
// MENULY_TEST_DATABASE_URL is set (CI sets it) and is skipped otherwise. The
// role app_migrator must exist (`menuly db roles`; dbtest.New creates it).
func TestCheckRLS(t *testing.T) {
	url := os.Getenv("MENULY_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MENULY_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	suffix := make([]byte, 4)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	schema := "rlscheck_" + hex.EncodeToString(suffix)
	exec := func(stmt string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	exec("CREATE SCHEMA " + schema)
	t.Cleanup(func() { _, _ = db.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE") })

	exec("CREATE TABLE " + schema + ".platform_terms (code text PRIMARY KEY)")
	exec("CREATE TABLE " + schema + ".items (id uuid PRIMARY KEY, restaurant_id uuid NOT NULL)")
	exec("CREATE TABLE " + schema + ".restaurants (id uuid PRIMARY KEY)")

	assertViolations(t, db, schema, map[string]string{
		"items":       "row level security is not enabled",
		"restaurants": "row level security is not enabled",
	})

	exec("ALTER TABLE " + schema + ".items ENABLE ROW LEVEL SECURITY")
	assertViolations(t, db, schema, map[string]string{
		"items":       "row level security is not forced",
		"restaurants": "row level security is not enabled",
	})

	exec("ALTER TABLE " + schema + ".items FORCE ROW LEVEL SECURITY")
	assertViolations(t, db, schema, map[string]string{
		"items":       "no row level security policy",
		"restaurants": "row level security is not enabled",
	})

	exec("CREATE POLICY tenant ON " + schema + ".items USING (restaurant_id = current_setting('app.restaurant_id', true)::uuid)")
	exec("ALTER TABLE " + schema + ".restaurants ENABLE ROW LEVEL SECURITY")
	exec("ALTER TABLE " + schema + ".restaurants FORCE ROW LEVEL SECURITY")
	exec("CREATE POLICY tenant ON " + schema + ".restaurants USING (id = current_setting('app.restaurant_id', true)::uuid)")
	assertViolations(t, db, schema, map[string]string{
		"items":       "no app_migrator policy",
		"restaurants": "no app_migrator policy",
	})

	// A policy that does not cover every command and every row is not enough.
	exec("CREATE POLICY migrator_all ON " + schema + ".items FOR SELECT TO app_migrator USING (true)")
	exec("CREATE POLICY migrator_all ON " + schema + ".restaurants TO app_migrator USING (true) WITH CHECK (true)")
	assertViolations(t, db, schema, map[string]string{
		"items": "no app_migrator policy",
	})

	exec("DROP POLICY migrator_all ON " + schema + ".items")
	exec("CREATE POLICY migrator_all ON " + schema + ".items TO app_migrator USING (true) WITH CHECK (true)")
	assertViolations(t, db, schema, map[string]string{})
}

func assertViolations(t *testing.T, db *sql.DB, schema string, want map[string]string) {
	t.Helper()
	got, err := CheckRLS(context.Background(), db, schema)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, v := range got {
		if want[v.Table] != v.Reason {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}
