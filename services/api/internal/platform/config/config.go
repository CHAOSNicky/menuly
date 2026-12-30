// Package config reads process configuration from environment variables.
//
// Secrets are never read from files in the repository. Locally they come from the
// developer's environment (see .env.example); in production they come from
// SSM Parameter Store through /etc/menuly/api.env (menuly-env, D-95).
package config

import (
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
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

	// SessionKey and TOTPKey are the root secrets of internal/identity.DeriveKeys.
	// Only serve needs them (RequireAPIKeys); local and test have fixed defaults.
	SessionKey string // MENULY_SESSION_KEY
	TOTPKey    string // MENULY_TOTP_KEY

	OriginPort    string // MENULY_ORIGIN_PORT; the local dev port in browser origins, refused in production
	MailFrom      string // MENULY_MAIL_FROM; default "Menuly <noreply@<domain>>"
	MailTransport string // MENULY_MAIL_TRANSPORT: smtp (default outside production) or ses (default and only value in production)
	SMTPAddr      string // SMTP_HOST:SMTP_PORT; empty when SMTP_HOST is unset
	AWSRegion     string // AWS_REGION; the ses transport's and the bucket's region

	// The private bucket (D-95). The endpoint and keys name a local
	// S3-compatible server and are refused in production.
	S3Bucket          string // MENULY_S3_BUCKET
	S3Endpoint        string // S3_ENDPOINT
	S3AccessKeyID     string // S3_ACCESS_KEY_ID
	S3SecretAccessKey string // S3_SECRET_ACCESS_KEY

	// MediaDir is the folder of the public pictures: the worker writes it and
	// Caddy serves it at /media/. MENULY_MEDIA_DIR.
	MediaDir string
	// PublicMenuDir is the folder of the built public menu app, whose
	// index.html the API fills as the first page. MENULY_PUBLIC_MENU_DIR.
	PublicMenuDir string

	// SarvamKey is the AI provider's key, given to the worker only. Without it
	// reading a menu fails and everything else works.
	SarvamKey string // MENULY_SARVAM_KEY
	// SarvamURL points the worker at a stand-in for the provider; refused in
	// production.
	SarvamURL string // MENULY_SARVAM_URL
}

// Mail transports accepted in MENULY_MAIL_TRANSPORT.
const (
	MailSMTP = "smtp"
	MailSES  = "ses"
)

// placeholderPrefix starts every placeholder secret of the repository; no
// production key may.
const placeholderPrefix = "CHANGE_ME"

// minKeyLength is the shortest accepted production session or TOTP key.
const minKeyLength = 32

// Fixed local and test key values. They are public placeholders and never
// accepted in production, where RequireAPIKeys needs the real keys.
const (
	localSessionKey = "CHANGE_ME_LOCAL_SESSION_KEY_0123456789"
	localTOTPKey    = "CHANGE_ME_LOCAL_TOTP_KEY_ABCDEFGHIJKL"
)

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

// The default MENULY_MEDIA_DIR: on the instance the folder Caddy serves,
// elsewhere one that git ignores.
const (
	productionMediaDir = "/var/lib/menuly/media"
	localMediaDir      = ".local/media"

	productionPublicMenuDir = "/opt/menuly/current/web/public-menu"
	localPublicMenuDir      = "apps/public-menu/dist"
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

	cfg.SessionKey, _ = lookup("MENULY_SESSION_KEY")
	cfg.TOTPKey, _ = lookup("MENULY_TOTP_KEY")
	cfg.OriginPort, _ = lookup("MENULY_ORIGIN_PORT")
	cfg.MailFrom, _ = lookup("MENULY_MAIL_FROM")
	cfg.SarvamKey, _ = lookup("MENULY_SARVAM_KEY")
	cfg.SarvamURL, _ = lookup("MENULY_SARVAM_URL")
	cfg.MailTransport, _ = lookup("MENULY_MAIL_TRANSPORT")
	cfg.AWSRegion, _ = lookup("AWS_REGION")
	cfg.S3Bucket, _ = lookup("MENULY_S3_BUCKET")
	cfg.S3Endpoint, _ = lookup("S3_ENDPOINT")
	cfg.S3AccessKeyID, _ = lookup("S3_ACCESS_KEY_ID")
	cfg.S3SecretAccessKey, _ = lookup("S3_SECRET_ACCESS_KEY")
	if host, _ := lookup("SMTP_HOST"); host != "" {
		cfg.SMTPAddr = net.JoinHostPort(host, valueOr(lookup, "SMTP_PORT", "1025"))
	}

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

	production := cfg.Env == EnvProduction
	if production && cfg.OriginPort != "" {
		return Config{}, errors.New("MENULY_ORIGIN_PORT is not allowed in production")
	}
	if production {
		for _, v := range []struct{ name, value string }{
			{"MENULY_SARVAM_URL", cfg.SarvamURL},
			{"S3_ENDPOINT", cfg.S3Endpoint},
			{"S3_ACCESS_KEY_ID", cfg.S3AccessKeyID},
			{"S3_SECRET_ACCESS_KEY", cfg.S3SecretAccessKey},
		} {
			if v.value != "" {
				return Config{}, fmt.Errorf("%s is not allowed in production", v.name)
			}
		}
	}
	mediaDir, publicMenuDir := localMediaDir, localPublicMenuDir
	if production {
		mediaDir, publicMenuDir = productionMediaDir, productionPublicMenuDir
	}
	cfg.PublicMenuDir = valueOr(lookup, "MENULY_PUBLIC_MENU_DIR", publicMenuDir)
	cfg.MediaDir = valueOr(lookup, "MENULY_MEDIA_DIR", mediaDir)
	if !production {
		if cfg.SessionKey == "" {
			cfg.SessionKey = localSessionKey
		}
		if cfg.TOTPKey == "" {
			cfg.TOTPKey = localTOTPKey
		}
	}
	if cfg.MailFrom == "" {
		cfg.MailFrom = "Menuly <noreply@" + cfg.Domain + ">"
	}
	// Production defaults to ses so the deployed environment files, which do not
	// set MENULY_MAIL_TRANSPORT, keep starting; smtp is refused there.
	if cfg.MailTransport == "" {
		cfg.MailTransport = MailSMTP
		if production {
			cfg.MailTransport = MailSES
		}
	}
	switch {
	case cfg.MailTransport == MailSES, cfg.MailTransport == MailSMTP && !production:
	case production:
		return Config{}, errors.New("MENULY_MAIL_TRANSPORT must be ses in production")
	default:
		return Config{}, fmt.Errorf("MENULY_MAIL_TRANSPORT %q is not one of smtp, ses", cfg.MailTransport)
	}
	return cfg, nil
}

// RequireAPIKeys checks the session and TOTP keys. Only serve calls it: the
// worker, migrate and event start without them. In production both are
// required, at least 32 characters, not a placeholder (CHANGE_ME...) and
// different from each other; the error never contains a key.
func (c Config) RequireAPIKeys() error {
	if c.Env != EnvProduction {
		return nil
	}
	for _, k := range []struct{ name, value string }{
		{"MENULY_SESSION_KEY", c.SessionKey},
		{"MENULY_TOTP_KEY", c.TOTPKey},
	} {
		if k.value == "" {
			return fmt.Errorf("%s is not set (required in production)", k.name)
		}
		if len(k.value) < minKeyLength {
			return fmt.Errorf("%s is shorter than %d characters", k.name, minKeyLength)
		}
		if strings.HasPrefix(k.value, placeholderPrefix) {
			return fmt.Errorf("%s is a placeholder value (production needs a real key)", k.name)
		}
	}
	if c.SessionKey == c.TOTPKey {
		return errors.New("MENULY_SESSION_KEY and MENULY_TOTP_KEY must differ")
	}
	return nil
}

// RequireStorage returns an error in production without a bucket: the API
// would otherwise answer every upload with 500.
func (c Config) RequireStorage() error {
	if c.Env == EnvProduction && c.S3Bucket == "" {
		return errors.New("MENULY_S3_BUCKET is not set (required in production)")
	}
	return nil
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
