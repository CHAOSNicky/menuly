package config

import (
	"errors"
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
