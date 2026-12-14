package config

import (
	"errors"
	"net/url"
	"strings"
	"testing"
)

func lookupFrom(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := fromLookup(lookupFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != EnvLocal || cfg.HTTPAddr != "127.0.0.1:8080" || cfg.DatabaseURL != "" {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
	if !errors.Is(cfg.RequireDatabase(), ErrMissingDatabaseURL) {
		t.Fatal("RequireDatabase must fail without DATABASE_URL")
	}
}

func TestRejectsUnknownEnv(t *testing.T) {
	if _, err := fromLookup(lookupFrom(map[string]string{"MENULY_ENV": "prod"})); err == nil {
		t.Fatal("expected error for unknown MENULY_ENV")
	}
}

func TestReadsValues(t *testing.T) {
	cfg, err := fromLookup(lookupFrom(map[string]string{
		"MENULY_ENV":       EnvProduction,
		"MENULY_DOMAIN":    "menuly.co.in",
		"MENULY_HTTP_ADDR": ":9090",
		"DATABASE_URL":     "postgres://example/db",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Env != EnvProduction || cfg.HTTPAddr != ":9090" || cfg.RequireDatabase() != nil {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

func TestDomainRequiredInProduction(t *testing.T) {
	_, err := fromLookup(lookupFrom(map[string]string{"MENULY_ENV": EnvProduction}))
	if err == nil || !strings.Contains(err.Error(), "MENULY_DOMAIN") {
		t.Fatalf("expected an error naming MENULY_DOMAIN, got %v", err)
	}
	cfg, err := fromLookup(lookupFrom(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Domain != "menuly.localhost" {
		t.Fatalf("local default domain = %q", cfg.Domain)
	}
	cfg, err = fromLookup(lookupFrom(map[string]string{"MENULY_ENV": EnvProduction, "MENULY_DOMAIN": "menuly.co.in"}))
	if err != nil || cfg.Domain != "menuly.co.in" {
		t.Fatalf("production domain: %+v, %v", cfg, err)
	}
}

func mustParse(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDatabaseURLFor(t *testing.T) {
	const placeholder = "CHANGE_ME"
	cfg := Config{DatabaseURL: "postgres://menuly:" + placeholder + "@127.0.0.1:5432/menuly?sslmode=disable"}
	got, err := cfg.DatabaseURLFor(RoleTenant)
	if err != nil {
		t.Fatal(err)
	}
	u := mustParse(t, got)
	pw, _ := u.User.Password()
	if u.User.Username() != "app_tenant" || pw != placeholder || u.Host != "127.0.0.1:5432" ||
		u.Path != "/menuly" || u.Query().Get("sslmode") != "disable" {
		t.Fatalf("unexpected URL %q", got)
	}

	cfg = Config{DatabaseURL: "postgres:///menuly?host=/run/postgresql"}
	got, err = cfg.DatabaseURLFor(RolePublic)
	if err != nil {
		t.Fatal(err)
	}
	want := mustParse(t, "postgres://app_public@/menuly?host=/run/postgresql")
	u = mustParse(t, got)
	if u.User.String() != want.User.String() || u.Host != want.Host || u.Path != want.Path || u.Query().Get("host") != "/run/postgresql" {
		t.Fatalf("got %q", got)
	}
	if _, hasPw := u.User.Password(); hasPw {
		t.Fatalf("no password expected: %q", got)
	}

	if _, err := (Config{}).DatabaseURLFor(RoleTenant); !errors.Is(err, ErrMissingDatabaseURL) {
		t.Fatalf("empty URL: %v", err)
	}
	_, err = (Config{DatabaseURL: "postgres://menuly:" + placeholder + "@host:notaport/db"}).DatabaseURLFor(RoleTenant)
	if err == nil || strings.Contains(err.Error(), placeholder) {
		t.Fatalf("unparsable URL error must not echo the URL: %v", err)
	}
}
