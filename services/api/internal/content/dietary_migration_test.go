package content_test

// Migration 00017 on a filled database: what the restaurant already agreed to is
// confirmed, the rest is not, and what waited for internal review waits for the
// restaurant.

import (
	"context"
	"database/sql"
	"testing"

	"github.com/google/uuid"
	"github.com/pressly/goose/v3"

	"github.com/chaosnicky/menuly/services/api/internal/content"
	"github.com/chaosnicky/menuly/services/api/internal/platform/config"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

func TestMigrationWithInternalReviewRow(t *testing.T) {
	f := newApFx(t)
	details := content.ItemContent{NameEN: "Masala Dosa", DietaryClass: "veg", AllergenState: content.AllergenContains, AllergenCodes: []string{"milk"}}
	item := func() uuid.UUID { id, _ := f.listed(); return id }

	inApp := f.baseline(item(), details)
	plainOnly := f.baseline(item(), content.ItemContent{NameEN: "Tea"})

	behalf := func(method string) content.Draft {
		d := f.awaiting(item(), f.admin, true, details)
		ev := f.evidence(f.owner, t0)
		ev.Method = method
		if _, err := f.onBehalf(f.adminB, d, ev); err != nil {
			t.Fatal(method, err, fieldsOf(err))
		}
		return d
	}
	byPhone, byEmail := behalf("phone"), behalf("email")

	// An external approval never changes dietary details, only carries them.
	known := item()
	f.baseline(known, details)
	described := details
	described.DescriptionEN = "Crisp."
	d := f.awaiting(known, f.admin, true, described)
	ev := f.evidence(f.owner, t0)
	if _, err := f.external(f.adminB, f.owner, d, ev); err != nil {
		t.Fatal(err)
	}
	external := d

	internal := f.draft(item(), f.admin, true, details)
	if err := f.submit(f.admin, true, internal, content.StateInternalReview); err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	url, err := f.d.Config.DatabaseURLFor(config.RoleMigrator)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sqlDB.Close() }()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.DownTo(ctx, 16); err != nil {
		t.Fatalf("down: %v", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up on a filled database: %v", err)
	}

	for name, want := range map[string]struct {
		rev          uuid.UUID
		by, recorder uuid.UUID
		via, state   string
	}{
		"approved in the app":         {inApp.ID, f.owner, uuid.Nil, "app", "approved"},
		"no diet details":             {plainOnly.ID, uuid.Nil, uuid.Nil, "", "approved"},
		"on behalf, by phone":         {byPhone.ID, f.owner, f.adminB, "phone", "approved"},
		"on behalf, by email":         {byEmail.ID, uuid.Nil, uuid.Nil, "", "approved"},
		"recorded, by WhatsApp":       {external.ID, f.owner, f.adminB, "whatsapp", "approved"},
		"waiting for internal review": {internal.ID, uuid.Nil, uuid.Nil, "", "awaiting_approval"},
	} {
		var by, recorder uuid.NullUUID
		var via, state string
		var submitted bool
		if err := f.d.Admin.QueryRow(ctx, `SELECT dietary_confirmed_by, dietary_recorded_by, coalesce(dietary_confirmed_via, ''), state, submitted_at IS NOT NULL
			FROM menu_item_revisions WHERE id = $1`, want.rev).Scan(&by, &recorder, &via, &state, &submitted); err != nil {
			t.Fatal(err)
		}
		if by.UUID != want.by || recorder.UUID != want.recorder || via != want.via || state != want.state || (state == content.StateAwaitingApproval && !submitted) {
			t.Errorf("%s: by %s, recorder %s, via %q, state %s, submitted %t", name, by.UUID, recorder.UUID, via, state, submitted)
		}
	}
}
