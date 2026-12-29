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

// The worker writes public pictures into the folder Caddy serves; outside
// production it is one that git ignores.
func TestMediaDir(t *testing.T) {
	production := map[string]string{"MENULY_ENV": EnvProduction, "MENULY_DOMAIN": "menuly.co.in"}
	set := map[string]string{"MENULY_MEDIA_DIR": "/srv/pictures"}
	for name, c := range map[string]struct {
		env  map[string]string
		want string
	}{
		"local":      {nil, ".local/media"},
		"test":       {map[string]string{"MENULY_ENV": EnvTest}, ".local/media"},
		"production": {production, "/var/lib/menuly/media"},
		"set":        {set, "/srv/pictures"},
	} {
		cfg, err := fromLookup(lookupFrom(c.env))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.MediaDir != c.want {
			t.Errorf("%s: MediaDir %q, want %q", name, cfg.MediaDir, c.want)
		}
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

func productionLookup(extra map[string]string) func(string) (string, bool) {
	m := map[string]string{
		"MENULY_ENV":            EnvProduction,
		"MENULY_DOMAIN":         "menuly.co.in",
		"MENULY_MAIL_TRANSPORT": MailSES,
	}
	for k, v := range extra {
		m[k] = v
	}
	return lookupFrom(m)
}

func TestKeysRequiredOnlyForServe(t *testing.T) {
	// The worker, migrate and event load a production config without the keys.
	cfg, err := fromLookup(productionLookup(nil))
	if err != nil {
		t.Fatalf("production config without keys must load: %v", err)
	}
	err = cfg.RequireAPIKeys()
	if err == nil || !strings.Contains(err.Error(), "MENULY_SESSION_KEY") {
		t.Fatalf("serve must refuse missing keys, got %v", err)
	}

	short := strings.Repeat("a", 31)
	long := strings.Repeat("b", 32)
	cfg, _ = fromLookup(productionLookup(map[string]string{"MENULY_SESSION_KEY": long, "MENULY_TOTP_KEY": short}))
	err = cfg.RequireAPIKeys()
	if err == nil || !strings.Contains(err.Error(), "MENULY_TOTP_KEY") || strings.Contains(err.Error(), short) {
		t.Fatalf("short TOTP key: %v", err)
	}
	cfg, _ = fromLookup(productionLookup(map[string]string{"MENULY_SESSION_KEY": long, "MENULY_TOTP_KEY": strings.Repeat("d", 32)}))
	if err := cfg.RequireAPIKeys(); err != nil {
		t.Fatalf("valid keys: %v", err)
	}
}

func TestProductionRefusesPlaceholderAndSharedKeys(t *testing.T) {
	good := strings.Repeat("b", 32)
	placeholder := "CHANGE_ME_" + strings.Repeat("c", 32)
	for name, keys := range map[string]map[string]string{
		"placeholder session key": {"MENULY_SESSION_KEY": placeholder, "MENULY_TOTP_KEY": good},
		"placeholder TOTP key":    {"MENULY_SESSION_KEY": good, "MENULY_TOTP_KEY": placeholder},
		"the same key twice":      {"MENULY_SESSION_KEY": good, "MENULY_TOTP_KEY": good},
	} {
		cfg, err := fromLookup(productionLookup(keys))
		if err != nil {
			t.Fatal(err)
		}
		err = cfg.RequireAPIKeys()
		if err == nil {
			t.Errorf("%s: accepted in production", name)
		} else if strings.Contains(err.Error(), good) || strings.Contains(err.Error(), placeholder) {
			t.Errorf("%s: the error holds a key: %v", name, err)
		}
	}
}

func TestLocalAndTestKeysDefault(t *testing.T) {
	for _, env := range []string{EnvLocal, EnvTest} {
		cfg, err := fromLookup(lookupFrom(map[string]string{"MENULY_ENV": env}))
		if err != nil {
			t.Fatal(err)
		}
		if len(cfg.SessionKey) < 32 || len(cfg.TOTPKey) < 32 || cfg.SessionKey == cfg.TOTPKey {
			t.Fatalf("%s: default keys %q %q", env, cfg.SessionKey, cfg.TOTPKey)
		}
		if err := cfg.RequireAPIKeys(); err != nil {
			t.Fatalf("%s: %v", env, err)
		}
	}
	cfg, _ := fromLookup(productionLookup(nil))
	if cfg.SessionKey != "" || cfg.TOTPKey != "" {
		t.Fatal("production must not default the keys")
	}
}

func TestOriginPortRefusedInProduction(t *testing.T) {
	_, err := fromLookup(productionLookup(map[string]string{"MENULY_ORIGIN_PORT": "8443"}))
	if err == nil || !strings.Contains(err.Error(), "MENULY_ORIGIN_PORT") {
		t.Fatalf("production: %v", err)
	}
	cfg, err := fromLookup(lookupFrom(map[string]string{"MENULY_ORIGIN_PORT": "8443"}))
	if err != nil || cfg.OriginPort != "8443" {
		t.Fatalf("local: %+v, %v", cfg, err)
	}
}

func TestMailTransportSESInProduction(t *testing.T) {
	m := map[string]string{"MENULY_ENV": EnvProduction, "MENULY_DOMAIN": "menuly.co.in", "MENULY_MAIL_TRANSPORT": MailSMTP}
	if _, err := fromLookup(lookupFrom(m)); err == nil || !strings.Contains(err.Error(), "ses") {
		t.Fatalf("production smtp must be refused: %v", err)
	}
	// Unset defaults to ses, so the deployed env files (no transport set) still load.
	delete(m, "MENULY_MAIL_TRANSPORT")
	if cfg, err := fromLookup(lookupFrom(m)); err != nil || cfg.MailTransport != MailSES {
		t.Fatalf("production default: %+v, %v", cfg, err)
	}
	if cfg, err := fromLookup(productionLookup(nil)); err != nil || cfg.MailTransport != MailSES {
		t.Fatalf("production ses: %+v, %v", cfg, err)
	}
	cfg, err := fromLookup(lookupFrom(nil))
	if err != nil || cfg.MailTransport != MailSMTP {
		t.Fatalf("local default: %+v, %v", cfg, err)
	}
	if _, err := fromLookup(lookupFrom(map[string]string{"MENULY_MAIL_TRANSPORT": "carrier-pigeon"})); err == nil {
		t.Fatal("unknown transport must be refused")
	}
}

func TestMailAndSMTPDefaults(t *testing.T) {
	cfg, err := fromLookup(lookupFrom(map[string]string{"SMTP_HOST": "127.0.0.1", "SMTP_PORT": "1025"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MailFrom != "Menuly <noreply@menuly.localhost>" || cfg.SMTPAddr != "127.0.0.1:1025" {
		t.Fatalf("defaults: %q %q", cfg.MailFrom, cfg.SMTPAddr)
	}
	if cfg.AWSRegion != "" {
		t.Fatalf("AWS region default %q", cfg.AWSRegion)
	}
	cfg, _ = fromLookup(lookupFrom(map[string]string{"AWS_REGION": "ap-south-1"}))
	if cfg.AWSRegion != "ap-south-1" {
		t.Fatalf("AWS_REGION: %q", cfg.AWSRegion)
	}
	cfg, _ = fromLookup(lookupFrom(map[string]string{"MENULY_MAIL_FROM": "Menuly <hello@example.test>"}))
	if cfg.MailFrom != "Menuly <hello@example.test>" || cfg.SMTPAddr != "" {
		t.Fatalf("override: %q %q", cfg.MailFrom, cfg.SMTPAddr)
	}
}

func TestStorageValues(t *testing.T) {
	cfg, err := fromLookup(lookupFrom(map[string]string{
		"MENULY_S3_BUCKET": "menuly-local", "S3_ENDPOINT": "http://127.0.0.1:8333",
		"S3_ACCESS_KEY_ID": "CHANGE_ME_A", "S3_SECRET_ACCESS_KEY": "CHANGE_ME_B",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.S3Bucket != "menuly-local" || cfg.S3Endpoint != "http://127.0.0.1:8333" ||
		cfg.S3AccessKeyID != "CHANGE_ME_A" || cfg.S3SecretAccessKey != "CHANGE_ME_B" {
		t.Fatalf("storage config: %+v", cfg)
	}
}

// Production reaches Amazon S3 through the instance role: an endpoint or keys
// from the environment would send restaurants' files elsewhere.
func TestStorageInProduction(t *testing.T) {
	production := func(extra map[string]string) (Config, error) {
		m := map[string]string{"MENULY_ENV": EnvProduction, "MENULY_DOMAIN": "menuly.co.in"}
		for k, v := range extra {
			m[k] = v
		}
		return fromLookup(lookupFrom(m))
	}
	for name, value := range map[string]string{
		"S3_ENDPOINT": "http://127.0.0.1:8333", "S3_ACCESS_KEY_ID": "CHANGE_ME_A", "S3_SECRET_ACCESS_KEY": "CHANGE_ME_B",
	} {
		if _, err := production(map[string]string{name: value}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s in production: %v", name, err)
		}
	}
	cfg, err := production(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := cfg.RequireStorage(); err == nil || !strings.Contains(err.Error(), "MENULY_S3_BUCKET") {
		t.Errorf("production without a bucket: %v", err)
	}
	cfg, err = production(map[string]string{"MENULY_S3_BUCKET": "menuly-data"})
	if err != nil || cfg.RequireStorage() != nil {
		t.Errorf("production with a bucket: %v, %v", err, cfg.RequireStorage())
	}
	local, err := fromLookup(lookupFrom(nil))
	if err != nil || local.RequireStorage() != nil {
		t.Errorf("local without a bucket: %v", err)
	}
}

// The provider key is optional: without it only the menu reader fails.
func TestSarvamKey(t *testing.T) {
	for _, value := range []string{"", "CHANGE_ME_PROVIDER_KEY"} {
		cfg, err := fromLookup(func(name string) (string, bool) {
			if name == "MENULY_SARVAM_KEY" {
				return value, value != ""
			}
			return "", false
		})
		if err != nil || cfg.SarvamKey != value {
			t.Errorf("%q: %q, %v", value, cfg.SarvamKey, err)
		}
	}
}

// A stand-in for the provider is for tests: in production it would take the
// menus and the key elsewhere.
func TestSarvamURL(t *testing.T) {
	const url = "http://127.0.0.1:8090"
	cfg, err := fromLookup(lookupFrom(map[string]string{"MENULY_SARVAM_URL": url}))
	if err != nil || cfg.SarvamURL != url {
		t.Errorf("local: %q, %v", cfg.SarvamURL, err)
	}
	_, err = fromLookup(lookupFrom(map[string]string{
		"MENULY_ENV": EnvProduction, "MENULY_DOMAIN": "menuly.co.in", "MENULY_SARVAM_URL": url,
	}))
	if err == nil || !strings.Contains(err.Error(), "MENULY_SARVAM_URL") {
		t.Errorf("production: %v", err)
	}
}
