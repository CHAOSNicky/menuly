// Package config reads process configuration from environment variables.
//
// Secrets are never read from files in the repository. Locally they come from the
// developer's environment (see .env.example); in production they come from
// SSM Parameter Store through /etc/menuly/menuly.env (menuly-env, D-95).
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
)

// Environment names accepted in MENULY_ENV.
const (
	EnvLocal      = "local"
	EnvTest       = "test"
	EnvProduction = "production"
)

// Config is the process configuration.
type Config struct {
	Env         string // MENULY_ENV
	HTTPAddr    string // MENULY_HTTP_ADDR
	DatabaseURL string // DATABASE_URL; required only by commands that use the database
	Domain      string // MENULY_DOMAIN; required in production, menuly.localhost otherwise
}

// Role is a PostgreSQL role the application connects as (doc 05 §2).
type Role string

// Database roles. Each has its own connection pool.
const (
	RoleMigrator Role = "app_migrator"
	RoleTenant   Role = "app_tenant"
	RolePlatform Role = "app_platform"
	RolePublic   Role = "app_public"
	RoleReadonly Role = "app_readonly"
)

// localDomain is the default MENULY_DOMAIN outside production.
const localDomain = "menuly.localhost"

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
	cfg.Domain = valueOr(lookup, "MENULY_DOMAIN", "")

	switch cfg.Env {
	case EnvLocal, EnvTest, EnvProduction:
	default:
		return Config{}, fmt.Errorf("MENULY_ENV %q is not one of local, test, production", cfg.Env)
	}
	if cfg.Domain == "" {
		if cfg.Env == EnvProduction {
			return Config{}, errors.New("MENULY_DOMAIN is not set (required in production)")
		}
		cfg.Domain = localDomain
	}
	return cfg, nil
}

// DatabaseURLFor returns DATABASE_URL with the user replaced by the role's name.
// The password, host, database and options stay. In production the URL has no
// password: peer authentication with the pg_ident map allows the role (D-95).
// Errors never contain the URL, because it may hold a password.
func (c Config) DatabaseURLFor(r Role) (string, error) {
	if c.DatabaseURL == "" {
		return "", ErrMissingDatabaseURL
	}
	u, err := url.Parse(c.DatabaseURL)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") {
		return "", errors.New("DATABASE_URL is not a valid postgres:// URL")
	}
	if pw, ok := u.User.Password(); ok {
		u.User = url.UserPassword(string(r), pw)
	} else {
		u.User = url.User(string(r))
	}
	return u.String(), nil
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
