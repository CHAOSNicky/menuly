// Package config reads process configuration from environment variables.
//
// Secrets are never read from files in the repository. Locally they come from the
// developer's environment (see .env.example); in AWS they will come from SSM
// Parameter Store (D-24b), wired in a later step.
package config

import (
	"errors"
	"fmt"
	"os"
)

// Environment names accepted in MENULY_ENV.
const (
	EnvLocal      = "local"
	EnvTest       = "test"
	EnvStaging    = "staging"
	EnvProduction = "production"
)

// Config is the process configuration.
type Config struct {
	Env         string // MENULY_ENV
	HTTPAddr    string // MENULY_HTTP_ADDR
	DatabaseURL string // DATABASE_URL; required only by commands that use the database
}

// ErrMissingDatabaseURL is returned by RequireDatabase when DATABASE_URL is unset.
var ErrMissingDatabaseURL = errors.New("DATABASE_URL is not set")

// FromEnv builds a Config from the process environment.
func FromEnv() (Config, error) {
	return fromLookup(os.LookupEnv)
}

func fromLookup(lookup func(string) (string, bool)) (Config, error) {
	cfg := Config{
		Env:      valueOr(lookup, "MENULY_ENV", EnvLocal),
		HTTPAddr: valueOr(lookup, "MENULY_HTTP_ADDR", "127.0.0.1:8080"),
	}
	cfg.DatabaseURL, _ = lookup("DATABASE_URL")

	switch cfg.Env {
	case EnvLocal, EnvTest, EnvStaging, EnvProduction:
	default:
		return Config{}, fmt.Errorf("MENULY_ENV %q is not one of local, test, staging, production", cfg.Env)
	}
	return cfg, nil
}

// RequireDatabase returns an error when no database URL is configured.
func (c Config) RequireDatabase() error {
	if c.DatabaseURL == "" {
		return ErrMissingDatabaseURL
	}
	return nil
}

func valueOr(lookup func(string) (string, bool), key, fallback string) string {
	if v, ok := lookup(key); ok && v != "" {
		return v
	}
	return fallback
}
