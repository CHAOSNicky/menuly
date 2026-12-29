package publishing_test

// Tests of migration 00059 (doc 05 §3.8): row-level security and the grants of
// every role on the versions of the live menu.

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
)

var versionTables = []string{"publications", "publication_items", "publication_categories", "publication_translations"}

func sqlState(err error) string {
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		return pe.Code
	}
	return ""
}

// published seeds a live menu for rid: a dish, a category and its translation,
// a snapshot and the pointer to it.
func (e *env) published(rid uuid.UUID) (snapshot uuid.UUID) {
	e.t.Helper()
	tiffin := e.category(rid, "Tiffin", 1)
	e.dish(rid, tiffin, 1, "Masala Dosa")
	e.categoryName(rid, tiffin, "Tiffin", "ತಿಂಡಿ")
	e.changed(rid, e.change(livemenu.KindFirst))
	snapshot = uuid.New()
	e.exec(`INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
		VALUES ($1, $2, 1, 'publish', 1, '{}', decode(repeat('ab', 32), 'hex'))`, snapshot, rid)
	e.exec(`INSERT INTO public_menus (restaurant_id, snapshot_id, version_no, first_published_at) VALUES ($1, $2, 1, now())`, rid, snapshot)
	return snapshot
}

// roleCase is one statement run as a role, rolled back afterwards; want is the
// SQLSTATE, or "" when it succeeds.
type roleCase struct {
	name, sql, want string
}

func runCases(t *testing.T, role string, tx func(fn func(pgx.Tx) error) error, cases []roleCase) {
	t.Helper()
	rollback := errors.New("rollback")
	for _, c := range cases {
		err := tx(func(tx pgx.Tx) error {
			if _, err := tx.Exec(context.Background(), c.sql); err != nil {
				return err
			}
			return rollback
		})
		if errors.Is(err, rollback) {
			err = nil
		}
		if got := sqlState(err); got != c.want || (c.want == "" && err != nil) {
			t.Errorf("%s: %s: SQLSTATE %q (%v), want %q", role, c.name, got, err, c.want)
		}
	}
}

func TestVersionsAreIsolated(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.published(restA)
	e.published(restB)
	e.do(restA, func(tx pgx.Tx) error {
		for _, table := range append([]string{"public_menus"}, versionTables...) {
			rows, err := tx.Query(context.Background(), `SELECT DISTINCT restaurant_id::text FROM `+table)
			if err != nil {
				return err
			}
			got, err := pgx.CollectRows(rows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			if !slices.Equal(got, []string{restA.String()}) {
				t.Errorf("%s: restaurant A sees %v", table, got)
			}
		}
		for _, table := range versionTables[1:] {
			tag, err := tx.Exec(context.Background(), `UPDATE `+table+` SET to_version = 2 WHERE restaurant_id = $1`, restB)
			if err != nil {
				return err
			}
			if tag.RowsAffected() != 0 {
				t.Errorf("%s: restaurant A closed %d rows of B", table, tag.RowsAffected())
			}
		}
		return nil
	})
	runCases(t, "tenant A writing for B", func(fn func(pgx.Tx) error) error { return e.in(restA, fn) }, []roleCase{
		{"a version", `INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
			SELECT '` + restB.String() + `', 2, 'save', id, '{}' FROM users LIMIT 1`, "42501"},
		{"a category row", `INSERT INTO publication_categories (restaurant_id, category_id, from_version, name_en, sort_order)
			VALUES ('` + restB.String() + `', gen_random_uuid(), 1, 'Tiffin', 1)`, "42501"},
	})
}

func TestVersionGrants(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	current := e.published(restA)
	old := uuid.New()
	e.exec(`INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
		VALUES ($1, $2, 1, 'change', 1, '{}', decode(repeat('cd', 32), 'hex'))`, old, restA)
	asset := uuid.New()
	e.exec(`INSERT INTO media_assets (id, restaurant_id, purpose, bucket, storage_key, uploaded_by)
		VALUES ($1, $2, 'dish_photo', 'private', 'test/asset', $3)`, asset, restA, e.user)
	e.exec(`INSERT INTO media_renditions (id, restaurant_id, asset_id, format, width, height, byte_size, storage_key)
		VALUES (gen_random_uuid(), $1, $2, 'webp', 320, 240, 10, 'test/rendition')`, restA, asset)

	ctx := context.Background()
	as := func(pool db.Beginner) func(fn func(pgx.Tx) error) error {
		return func(fn func(pgx.Tx) error) error { return db.InTx(ctx, pool, fn) }
	}
	all := append(append([]string{}, versionTables...), "public_menus", "public_snapshots")

	runCases(t, "app_tenant", func(fn func(pgx.Tx) error) error { return e.in(restA, fn) }, []roleCase{
		{"change a version", `UPDATE publications SET kind = 'save'`, "42501"},
		{"delete a version", `DELETE FROM publications`, "42501"},
		{"delete a row", `DELETE FROM publication_items`, "42501"},
		{"read the public menu's state", `SELECT * FROM public_menus`, ""},
		{"write the public menu's state", `UPDATE public_menus SET checked_at = now()`, "42501"},
		{"read snapshots", `SELECT 1 FROM public_snapshots`, "42501"},
		{"name a public picture", `UPDATE media_renditions SET published_name = 'x'`, "42501"},
		{"tell of a restore", `INSERT INTO team_changes (id, restaurant_id, event_id, kind, subject_type, subject_id, made_by, made_at)
			SELECT gen_random_uuid(), '` + restA.String() + `', gen_random_uuid(), 'restored', 'restaurant', gen_random_uuid(), id, now()
			FROM users LIMIT 1`, ""},
	})

	platform := []roleCase{
		{"read photos", `SELECT * FROM photo_versions`, ""},
		{"read branding", `SELECT * FROM branding_revisions`, ""},
		{"insert a snapshot", `INSERT INTO public_snapshots (id, restaurant_id, version_no, trigger, schema_version, document, sha256)
			VALUES (gen_random_uuid(), '` + restA.String() + `', 1, 'scheduled', 1, '{}', decode(repeat('ab', 32), 'hex'))`, ""},
		{"write the public menu's state", `UPDATE public_menus SET checked_at = now(), failed_code = 'x', failed_at = now()`, ""},
		{"move the first publication", `UPDATE public_menus SET first_published_at = first_published_at + interval '1 day'`, "23514"},
		{"clear the first publication", `UPDATE public_menus SET first_published_at = NULL`, "23514"},
		{"delete the public menu's state", `DELETE FROM public_menus`, ""},
		{"name a public picture", `UPDATE media_renditions SET published_name = 'x', published_at = now(), unused_since = now()`, ""},
		{"change a picture", `UPDATE media_renditions SET width = 1`, "42501"},
		{"write a version", `INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
			SELECT '` + restA.String() + `', 9, 'save', id, '{}' FROM users LIMIT 1`, "42501"},
		{"close a row", `UPDATE publication_items SET to_version = 2`, "42501"},
	}
	for _, table := range all {
		platform = append(platform, roleCase{"read " + table, `SELECT * FROM ` + table, ""})
	}
	runCases(t, "app_platform", as(e.d.Pools.Platform), platform)

	public := []roleCase{
		{"the pointer", `SELECT restaurant_id, snapshot_id FROM public_menus`, ""},
		{"the rest of the state", `SELECT version_no FROM public_menus`, "42501"},
		{"the document", `SELECT id, restaurant_id, sha256, document FROM public_snapshots`, ""},
		{"the rest of a snapshot", `SELECT version_no FROM public_snapshots`, "42501"},
		{"write the pointer", `UPDATE public_menus SET snapshot_id = NULL`, "42501"},
	}
	for _, table := range versionTables {
		public = append(public, roleCase{"read " + table, `SELECT 1 FROM ` + table, "42501"})
	}
	runCases(t, "app_public", as(e.d.Pools.Public), public)

	rows, err := e.d.Pools.Public.Query(ctx, `SELECT id::text FROM public_snapshots`)
	if err != nil {
		t.Fatal(err)
	}
	seen, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(seen, []string{current.String()}) {
		t.Errorf("app_public sees snapshots %v, want only %v", seen, current)
	}

	var diner []roleCase
	for _, table := range all {
		diner = append(diner, roleCase{"read " + table, `SELECT 1 FROM ` + table, "42501"})
	}
	runCases(t, "app_diner", func(fn func(pgx.Tx) error) error {
		return db.InDinerTx(ctx, e.d.Pools.Tenant, restA, fn)
	}, diner)

	for _, table := range all {
		var read, write bool
		if err := e.d.Admin.QueryRow(ctx, `SELECT has_table_privilege('app_readonly', $1, 'SELECT'),
			has_table_privilege('app_readonly', $1, 'INSERT, UPDATE, DELETE')`, table).Scan(&read, &write); err != nil {
			t.Fatal(err)
		}
		if !read || write {
			t.Errorf("app_readonly on %s: read %v, write %v", table, read, write)
		}
	}
}

// A row of a version is closed once, from NULL, and nothing else of it changes.
func TestTenantCannotRewriteAVersion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.published(restA)
	tenant := func(fn func(pgx.Tx) error) error { return e.in(restA, fn) }
	columns := map[string]string{
		"publication_items": "sort_order = 9", "publication_categories": "name_en = 'x'", "publication_translations": "locale = 'hi'",
	}
	for table, set := range columns {
		runCases(t, table+", open row", tenant, []roleCase{
			{"change another column", `UPDATE ` + table + ` SET ` + set, "42501"},
			{"close before it began", `UPDATE ` + table + ` SET to_version = 1`, "23514"},
		})
		e.exec(`INSERT INTO publications (restaurant_id, version_no, kind, actor_user_id, changes)
			VALUES ($1, 2, 'save', $2, '{}'), ($1, 3, 'save', $2, '{}') ON CONFLICT DO NOTHING`, restA, e.user)
		e.do(restA, func(tx pgx.Tx) error {
			_, err := tx.Exec(context.Background(), `UPDATE `+table+` SET to_version = 2`)
			return err
		})
		runCases(t, table+", closed row", tenant, []roleCase{
			{"close again", `UPDATE ` + table + ` SET to_version = 3`, "23514"},
			{"open again", `UPDATE ` + table + ` SET to_version = NULL`, "23514"},
		})
	}
}
