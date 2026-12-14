// Package dbtest gives integration tests a private database.
//
// Tests run against the PostgreSQL named by MENULY_TEST_DATABASE_URL, which
// must be a superuser URL (the local stack, CI, or a local cluster). Every New
// call creates a fresh database, ensures the roles, applies the migrations as
// app_migrator, opens the pools and drops the database when the test ends.
// Without the variable the test is skipped.
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver for goose
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

// DB is one test database.
type DB struct {
	Name     string        // database name
	URL      string        // superuser URL of this database
	Config   config.Config // DatabaseURL = URL; used to open per-role pools
	Password string        // password given to the roles (from the superuser URL)
	Admin    *pgx.Conn     // superuser connection to this database
	Pools    *db.Pools     // nil for NewUnmigrated

	maintenance *pgx.Conn
}

// BaseURL returns MENULY_TEST_DATABASE_URL or skips the test.
func BaseURL(t testing.TB) string {
	t.Helper()
	u := os.Getenv("MENULY_TEST_DATABASE_URL")
	if u == "" {
		t.Skip("MENULY_TEST_DATABASE_URL not set")
	}
	return u
}

// NewUnmigrated creates an empty database: no roles ensured, no migrations.
func NewUnmigrated(t *testing.T) *DB {
	t.Helper()
	base := BaseURL(t)
	ctx := context.Background()

	maint, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatalf("connect to MENULY_TEST_DATABASE_URL: %v", err)
	}
	suffix := make([]byte, 5)
	if _, err := rand.Read(suffix); err != nil {
		t.Fatal(err)
	}
	name := "menuly_t_" + hex.EncodeToString(suffix)
	if _, err := maint.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		_ = maint.Close(ctx)
		t.Fatalf("create database: %v", err)
	}

	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	u.Path = "/" + name
	pw, _ := u.User.Password()
	d := &DB{Name: name, URL: u.String(), Password: pw, maintenance: maint}
	d.Config = config.Config{DatabaseURL: d.URL}

	d.Admin, err = pgx.Connect(ctx, d.URL)
	if err != nil {
		t.Fatalf("connect to %s: %v", name, err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		if d.Pools != nil {
			d.Pools.Close()
		}
		_ = d.Admin.Close(ctx)
		_, _ = maint.Exec(ctx, "DROP DATABASE IF EXISTS "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		_ = maint.Close(ctx)
	})
	return d
}

// New creates a database with roles, migrations and pools.
func New(t *testing.T) *DB {
	t.Helper()
	d := NewUnmigrated(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if err := db.EnsureRoles(ctx, d.Admin, d.Name, d.Password); err != nil {
		t.Fatalf("EnsureRoles: %v", err)
	}
	d.Migrate(t, 0)
	pools, err := db.Open(ctx, d.Config, db.Sizes{Tenant: 4, Platform: 4, Public: 4})
	if err != nil {
		t.Fatalf("open pools: %v", err)
	}
	d.Pools = pools
	return d
}

// Connect opens another superuser connection to the test database.
func (d *DB) Connect(ctx context.Context) (*pgx.Conn, error) {
	return pgx.Connect(ctx, d.URL)
}

// Migrate applies migrations as app_migrator, up to version upTo (0 = all).
func (d *DB) Migrate(t testing.TB, upTo int64) {
	t.Helper()
	if err := d.MigrateErr(upTo); err != nil {
		t.Fatalf("migrate: %v", err)
	}
}

// MigrateErr is Migrate returning the error.
func (d *DB) MigrateErr(upTo int64) error {
	ctx := context.Background()
	migratorURL, err := d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		return err
	}
	sqlDB, err := sql.Open("pgx", migratorURL)
	if err != nil {
		return err
	}
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		return err
	}
	if upTo > 0 {
		_, err = provider.UpTo(ctx, upTo)
		return err
	}
	if _, err = provider.Up(ctx); err != nil {
		return err
	}
	// River's access rules use app_current_restaurant(), so they follow goose.
	return d.RiverUp(ctx)
}

// RiverUp applies River's migrations and access rules as app_migrator.
func (d *DB) RiverUp(ctx context.Context) error {
	migratorURL, err := d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		return err
	}
	pool, err := pgxpool.New(ctx, migratorURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return migrations.RiverUp(ctx, pool)
}
