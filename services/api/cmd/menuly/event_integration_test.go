package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

const testSHA = "0123456789abcdef0123456789abcdef01234567"

func setVersion(t *testing.T, v string) {
	t.Helper()
	old := buildinfo.Version
	buildinfo.Version = v
	t.Cleanup(func() { buildinfo.Version = old })
}

func eventCount(t *testing.T, d *dbtest.DB) int {
	t.Helper()
	var n int
	if err := d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestReleaseDeployedRecorded(t *testing.T) {
	d := dbtest.New(t)
	setVersion(t, testSHA)
	cfg := config.Config{Env: config.EnvTest, DatabaseURL: d.URL, Domain: "menuly.localhost"}

	var out bytes.Buffer
	if err := releaseDeployed(context.Background(), cfg, []string{"--deployed-by", "deploy-workflow"}, &out); err != nil {
		t.Fatal(err)
	}

	var (
		name, actorKind, source, version string
		payload                          string
		restaurant                       *string
		eventID                          string
	)
	err := d.Admin.QueryRow(context.Background(), `SELECT event_id::text, event_name, actor_kind, source_app, app_version,
		restaurant_id::text, payload::text FROM audit_logs`).Scan(&eventID, &name, &actorKind, &source, &version, &restaurant, &payload)
	if err != nil {
		t.Fatal(err)
	}
	if name != "release.deployed" || actorKind != "system" || source != "cli" || version != testSHA || restaurant != nil {
		t.Errorf("row: %s %s %s %s %v", name, actorKind, source, version, restaurant)
	}
	var latest int
	if err := d.Admin.QueryRow(context.Background(), `SELECT max(version_id) FROM goose_db_version WHERE is_applied`).Scan(&latest); err != nil || latest < 2 {
		t.Fatalf("goose version %d, %v", latest, err)
	}
	var ok bool
	err = d.Admin.QueryRow(context.Background(), `SELECT payload = jsonb_build_object('git_sha', $1::text, 'environment', 'test',
		'migration_version', $2::int, 'deployed_by', 'deploy-workflow') FROM audit_logs`, testSHA, latest).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("payload %s does not match (ok=%v, err=%v)", payload, ok, err)
	}
	if want := "release.deployed " + eventID + " " + testSHA + "\n"; out.String() != want {
		t.Errorf("output %q, want %q", out.String(), want)
	}
}

func TestReleaseDeployedRejectsLabel(t *testing.T) {
	d := dbtest.New(t)
	setVersion(t, testSHA)
	cfg := config.Config{Env: config.EnvTest, DatabaseURL: d.URL, Domain: "menuly.localhost"}
	for _, args := range [][]string{
		{"--deployed-by", "founder"},
		{"--deployed-by", ""},
		{},
		{"--deployed-by", "deploy-workflow", "extra"},
	} {
		err := releaseDeployed(context.Background(), cfg, args, &bytes.Buffer{})
		var ue usageError
		if !errors.As(err, &ue) {
			t.Errorf("args %v: err = %v, want a usage error (exit 64)", args, err)
		}
	}
	if n := eventCount(t, d); n != 0 {
		t.Fatalf("%d events recorded by rejected commands", n)
	}
}

func TestReleaseDeployedDevVersion(t *testing.T) {
	d := dbtest.New(t)
	setVersion(t, "dev")

	cfg := config.Config{Env: config.EnvLocal, DatabaseURL: d.URL, Domain: "menuly.localhost"}
	var out bytes.Buffer
	if err := releaseDeployed(context.Background(), cfg, []string{"--deployed-by", "deploy-workflow"}, &out); err != nil {
		t.Fatalf("local: %v", err)
	}
	if !strings.Contains(out.String(), strings.Repeat("0", 40)) {
		t.Errorf("local output %q: want the all-zero SHA", out.String())
	}

	cfg.Env = config.EnvProduction
	if err := releaseDeployed(context.Background(), cfg, []string{"--deployed-by", "deploy-workflow"}, &bytes.Buffer{}); err == nil {
		t.Fatal("production accepted the dev version")
	}
	if n := eventCount(t, d); n != 1 {
		t.Fatalf("events = %d, want 1 (the local one)", n)
	}
}

// TestReleaseDeployedUsesTenantRole: the command reads the migration version
// and writes the platform event as app_tenant, so it still works when
// app_platform has no access (the platform_insert policy, migration 00004).
func TestReleaseDeployedUsesTenantRole(t *testing.T) {
	d := dbtest.New(t)
	setVersion(t, testSHA)
	if _, err := d.Admin.Exec(context.Background(), `REVOKE ALL ON goose_db_version, audit_logs FROM app_platform`); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Env: config.EnvTest, DatabaseURL: d.URL, Domain: "menuly.localhost"}
	var out bytes.Buffer
	if err := releaseDeployed(context.Background(), cfg, []string{"--deployed-by", "deploy-workflow"}, &out); err != nil {
		t.Fatal(err)
	}
	if n := eventCount(t, d); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
}
