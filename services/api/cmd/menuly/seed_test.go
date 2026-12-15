package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
)

func TestSeedRefusedInProduction(t *testing.T) {
	// The refusal comes before any connection: the URL points nowhere.
	cfg := config.Config{Env: config.EnvProduction, DatabaseURL: "postgres://nobody@127.0.0.1:1/none?sslmode=disable"}
	var out bytes.Buffer
	err := seed(context.Background(), cfg, []string{"e2e"}, &out)
	if err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("want a refusal, got %v", err)
	}
	if out.Len() != 0 {
		t.Errorf("printed %q", out.String())
	}
}

func TestSeedUsage(t *testing.T) {
	cfg := config.Config{Env: config.EnvTest}
	for _, args := range [][]string{nil, {"other"}, {"e2e", "extra"}} {
		if err := seed(context.Background(), cfg, args, &bytes.Buffer{}); !isUsage(err) {
			t.Errorf("%v: want a usage error, got %v", args, err)
		}
	}
}

// seedState is every seeded row in a comparable form (password hashes carry a
// random salt, so they are compared by whether they verify).
const seedStateSQL = `SELECT coalesce(string_agg(x, E'\n' ORDER BY x), '') FROM (
  SELECT 'r|' || id || '|' || slug || '|' || kind || '|' || status || '|' || dashboard_access || '|' || version AS x FROM restaurants
  UNION ALL SELECT 'u|' || id || '|' || email || '|' || kind || '|' || status || '|' || (password_hash IS NOT NULL) || '|' || updated_at FROM users
  UNION ALL SELECT 'm|' || id || '|' || restaurant_id || '|' || user_id || '|' || role_id || '|' || is_owner || '|' || status || '|' || version FROM restaurant_memberships
  UNION ALL SELECT 'a|' || user_id || '|' || role_id FROM internal_role_assignments
  UNION ALL SELECT 'f|' || user_id FROM totp_factors
  UNION ALL SELECT 'l|' || event_name FROM audit_logs
) s`

func TestSeedIdempotent(t *testing.T) {
	e := newAdminEnv(t)
	run := func() string {
		var out bytes.Buffer
		if err := seed(context.Background(), e.cfg, []string{"e2e"}, &out); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	first := run()
	var state1 string
	if err := e.d.Admin.QueryRow(context.Background(), seedStateSQL).Scan(&state1); err != nil {
		t.Fatal(err)
	}
	second := run()
	var state2 string
	if err := e.d.Admin.QueryRow(context.Background(), seedStateSQL).Scan(&state2); err != nil {
		t.Fatal(err)
	}
	if state1 != state2 {
		t.Errorf("a second run changed the state:\n%s\n---\n%s", state1, state2)
	}
	if first != second {
		t.Errorf("output differs between runs:\n%s\n---\n%s", first, second)
	}
	for _, secret := range []string{seedPassword, "argon2id"} {
		if strings.Contains(first, secret) {
			t.Errorf("output contains %q", secret)
		}
	}

	if n := e.count(`SELECT count(*) FROM restaurants WHERE kind = 'test'`); n != 2 {
		t.Errorf("test restaurants = %d, want 2", n)
	}
	if n := e.count(`SELECT count(*) FROM users WHERE status = 'active'`); n != 9 {
		t.Errorf("active users = %d, want 9", n)
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id WHERE r.key = 'platform_owner'`); n != 2 {
		t.Errorf("platform owners = %d, want 2 (D-50)", n)
	}
	if n := e.count(`SELECT count(*) FROM totp_factors`); n != 0 {
		t.Errorf("totp factors = %d, want 0", n)
	}
	for role, want := range map[string]int{"owner": 2, "manager": 1, "staff": 1} {
		if n := e.count(`SELECT count(*) FROM restaurant_memberships m JOIN roles r ON r.id = m.role_id WHERE r.key = $1 AND m.status = 'active'`, role); n != want {
			t.Errorf("%s memberships = %d, want %d", role, n, want)
		}
	}
	if n := e.count(`SELECT count(*) FROM restaurant_memberships WHERE is_owner`); n != 2 {
		t.Errorf("owner memberships = %d, want 2", n)
	}

	rows, err := e.d.Admin.Query(context.Background(), `SELECT password_hash FROM users`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			t.Fatal(err)
		}
		if ok, err := identity.VerifyPassword(context.Background(), h, seedPassword); err != nil || !ok {
			t.Errorf("a seeded password does not verify: %v", err)
		}
	}
}
