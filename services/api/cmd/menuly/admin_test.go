package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

type adminEnv struct {
	t   *testing.T
	d   *dbtest.DB
	cfg config.Config
}

func newAdminEnv(t *testing.T) *adminEnv {
	t.Helper()
	d := dbtest.New(t)
	tx, err := d.Admin.Begin(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if err := migrations.SyncSystemRoles(context.Background(), tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(context.Background()); err != nil {
		t.Fatal(err)
	}
	return &adminEnv{t: t, d: d, cfg: config.Config{Env: config.EnvTest, DatabaseURL: d.URL, Domain: "menuly.localhost"}}
}

func (e *adminEnv) exec(sql string, args ...any) {
	e.t.Helper()
	if _, err := e.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
}

func (e *adminEnv) count(sql string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.d.Admin.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (e *adminEnv) run(args ...string) (string, error) {
	var out bytes.Buffer
	err := admin(context.Background(), e.cfg, args, &out)
	return out.String(), err
}

func isUsage(err error) bool {
	var ue usageError
	return errors.As(err, &ue)
}

func TestInvitePlatformOwnerCommand(t *testing.T) {
	e := newAdminEnv(t)
	out, err := e.run("invite-platform-owner", "--email", "owner2@example.test", "--name", "Second Owner")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "owner2@example.test") {
		t.Errorf("the command printed the email: %q", out)
	}
	var user uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT id FROM users WHERE email = 'owner2@example.test' AND kind = 'internal'
		AND status = 'invited' AND full_name = 'Second Owner' AND password_hash IS NULL AND ui_locale = 'en'`).Scan(&user); err != nil {
		t.Fatalf("the invited user: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments a JOIN roles r ON r.id = a.role_id WHERE a.user_id = $1 AND r.key = 'platform_owner'`, user); n != 1 {
		t.Errorf("platform_owner assignments: %d", n)
	}
	var token uuid.UUID
	if err := e.d.Admin.QueryRow(context.Background(), `SELECT id FROM auth_tokens WHERE user_id = $1 AND purpose = 'invitation' AND token_hash IS NULL`, user).Scan(&token); err != nil {
		t.Fatalf("the invitation token: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM river.river_job WHERE kind = 'notify.auth_email' AND args->>'token_id' = $1`, token.String()); n != 1 {
		t.Errorf("email jobs: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'user.invited' AND source_app = 'cli' AND restaurant_id IS NULL
		AND actor_kind = 'system' AND target_id = $1 AND payload->>'invited_role' = 'platform_owner' AND payload->>'invitation_id' = $2`, user, token.String()); n != 1 {
		t.Errorf("user.invited events: %d", n)
	}
	// Run again while invited: a new link, one assignment.
	if _, err := e.run("invite-platform-owner", "--email", "owner2@example.test", "--name", "Second Owner"); err != nil {
		t.Fatal(err)
	}
	if n := e.count(`SELECT count(*) FROM internal_role_assignments WHERE user_id = $1`, user); n != 1 {
		t.Errorf("assignments after a second run: %d", n)
	}
}

func TestInvitePlatformOwnerRefusesBadInput(t *testing.T) {
	e := newAdminEnv(t)
	for _, args := range [][]string{
		{"invite-platform-owner"},
		{"invite-platform-owner", "--email", "owner2@example.test"},
		{"invite-platform-owner", "--name", "Second Owner"},
		{"invite-platform-owner", "--email", "not an email", "--name", "Second Owner"},
		{"invite-platform-owner", "--email", "owner2@example.test", "--name", "Second Owner", "extra"},
		{"nonesuch"},
		{},
	} {
		if _, err := e.run(args...); !isUsage(err) {
			t.Errorf("args %v: err = %v, want a usage error", args, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM users`); n != 0 {
		t.Errorf("%d users created by refused commands", n)
	}
}

func TestAdminCommandsRefuseLocalUnlessForced(t *testing.T) {
	e := newAdminEnv(t)
	e.cfg.Env = config.EnvLocal
	inv := []string{"invite-platform-owner", "--email", "owner2@example.test", "--name", "Second Owner"}
	if _, err := e.run(inv...); !errors.Is(err, errLocalRefused) {
		t.Fatalf("local run: %v, want errLocalRefused", err)
	}
	if _, err := e.run("break-glass", "totp-reset", "--email", "owner2@example.test", "--issue", "7", "--reason", "test"); !errors.Is(err, errLocalRefused) {
		t.Fatalf("local break-glass: %v, want errLocalRefused", err)
	}
	if n := e.count(`SELECT count(*) FROM users`); n != 0 {
		t.Fatalf("%d users created by a refused local run", n)
	}
	if _, err := e.run(append(inv, "--force-local")...); err != nil {
		t.Fatalf("forced local run: %v", err)
	}
}

func TestBreakGlassRecordsEvents(t *testing.T) {
	e := newAdminEnv(t)
	user := uuid.New()
	e.exec(`INSERT INTO users (id, email, full_name, kind, status, password_hash) VALUES ($1, 'owner1@example.test', 'First Owner', 'internal', 'active', 'x')`, user)
	e.exec(`INSERT INTO totp_factors (user_id, secret_encrypted, enrolled_at) VALUES ($1, '\x00', now())`, user)
	e.exec(`INSERT INTO recovery_codes (id, user_id, code_hash) VALUES ($1, $2, 'x')`, uuid.New(), user)
	e.exec(`INSERT INTO sessions (id, user_id, token_hash, app, mfa_verified_at, idle_expires_at, absolute_expires_at)
		VALUES ($1, $2, '\x01', 'admin', now(), now() + interval '1 hour', now() + interval '2 hours')`, uuid.New(), user)

	base := []string{"break-glass", "totp-reset", "--email", "owner1@example.test"}
	// --issue and --reason are both needed, and the issue is a number.
	for _, extra := range [][]string{
		{}, {"--issue", "42"}, {"--reason", "lost device"},
		{"--issue", "abc", "--reason", "lost device"}, {"--issue", "0", "--reason", "lost device"},
		{"--issue", "-3", "--reason", "lost device"},
		{"--issue", "1000000000", "--reason", "lost device"}, // more than the 9 digits of the event schema {"--issue", "42", "--reason", "  "},
	} {
		if _, err := e.run(append(append([]string{}, base...), extra...)...); !isUsage(err) {
			t.Errorf("extra %v: err = %v, want a usage error", extra, err)
		}
	}
	if n := e.count(`SELECT count(*) FROM audit_logs`); n != 0 {
		t.Fatalf("a refused command recorded %d events", n)
	}
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, user); n != 1 {
		t.Fatal("a refused command removed the factor")
	}

	out, err := e.run(append(append([]string{}, base...), "--issue", "42", "--reason", "lost device and codes")...)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "owner1@example.test") {
		t.Errorf("the command printed the email: %q", out)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.break_glass_used' AND source_app = 'cli' AND restaurant_id IS NULL
		AND target_type = 'user' AND target_id = $1 AND payload = '{"operator":"issue-42","reason":"lost device and codes"}'`, user); n != 1 {
		t.Errorf("auth.break_glass_used events: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs WHERE event_name = 'auth.totp_reset' AND source_app = 'cli' AND restaurant_id IS NULL
		AND target_id = $1 AND payload = '{"reset_by":"break_glass","verification_method":"break_glass"}'`, user); n != 1 {
		t.Errorf("auth.totp_reset events: %d", n)
	}
	if n := e.count(`SELECT count(*) FROM totp_factors WHERE user_id = $1`, user) + e.count(`SELECT count(*) FROM recovery_codes WHERE user_id = $1`, user) +
		e.count(`SELECT count(*) FROM sessions WHERE user_id = $1 AND revoked_at IS NULL`, user); n != 0 {
		t.Errorf("%d factor, code or live session rows left", n)
	}

	// An unknown email records nothing.
	before := e.count(`SELECT count(*) FROM audit_logs`)
	if _, err := e.run("break-glass", "totp-reset", "--email", "nobody@example.test", "--issue", "43", "--reason", "x"); err == nil || isUsage(err) {
		t.Errorf("unknown email: %v", err)
	}
	if n := e.count(`SELECT count(*) FROM audit_logs`); n != before {
		t.Errorf("an unknown email recorded %d events", n-before)
	}
}
