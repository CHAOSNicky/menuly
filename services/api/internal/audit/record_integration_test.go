package audit_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

const sha = "0123456789abcdef0123456789abcdef01234567"

func deployed() audit.Event {
	return audit.Event{
		Name: "release.deployed",
		Payload: map[string]any{
			"git_sha": sha, "environment": "test", "migration_version": 2, "deployed_by": "deploy-workflow",
		},
	}
}

func count(t *testing.T, d *dbtest.DB, where string, args ...any) int {
	t.Helper()
	var n int
	if err := d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs `+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRecordWritesEnvelope is checklist item F3 for the one class A event T4
// registers: every required column is filled.
func TestRecordWritesEnvelope(t *testing.T) {
	d := dbtest.New(t)
	old := buildinfo.Version
	buildinfo.Version = sha
	t.Cleanup(func() { buildinfo.Version = old })

	ctx := logging.WithRequestID(context.Background(), "req-42")
	ctx = audit.WithSource(ctx, "worker")
	var id uuid.UUID
	err := db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
		var err error
		id, err = audit.Record(ctx, tx, deployed())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}

	var (
		eventID                          uuid.UUID
		name, actorKind, source, version string
		eventVersion                     int
		occurred                         time.Time
		restaurant                       *uuid.UUID
		requestID                        *string
		payload                          string
	)
	err = d.Admin.QueryRow(context.Background(), `SELECT event_id, event_name, event_version, occurred_at, restaurant_id,
		actor_kind, source_app, request_id, app_version, payload::text FROM audit_logs`).
		Scan(&eventID, &name, &eventVersion, &occurred, &restaurant, &actorKind, &source, &requestID, &version, &payload)
	if err != nil {
		t.Fatal(err)
	}
	if eventID != id || id.Version() != 7 {
		t.Errorf("event_id %s, returned %s (want the same v7 ID)", eventID, id)
	}
	if name != "release.deployed" || eventVersion != 1 || restaurant != nil {
		t.Errorf("name %q, version %d, restaurant %v", name, eventVersion, restaurant)
	}
	if actorKind != "system" || source != "worker" {
		t.Errorf("actor_kind %q, source_app %q", actorKind, source)
	}
	if requestID == nil || *requestID != "req-42" || version != sha {
		t.Errorf("request_id %v, app_version %q", requestID, version)
	}
	if time.Since(occurred) > time.Minute || payload == "{}" {
		t.Errorf("occurred_at %v, payload %s", occurred, payload)
	}
}

func TestRecordDefaultsToSystemAndCLI(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	err := db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
		_, err := audit.Record(ctx, tx, deployed())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `WHERE actor_kind = 'system' AND source_app = 'cli' AND request_id IS NULL`); n != 1 {
		t.Fatalf("rows with the defaults: %d", n)
	}
}

func TestRecordNoEventOnRollback(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	boom := errors.New("boom")
	err := db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
		if _, err := audit.Record(ctx, tx, deployed()); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if n := count(t, d, ""); n != 0 {
		t.Fatalf("%d rows after a rollback", n)
	}
}

func TestRecordExactlyOnce(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	var id uuid.UUID
	err := db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
		var err error
		id, err = audit.Record(ctx, tx, deployed())
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `WHERE event_id = $1`, id); n != 1 {
		t.Fatalf("rows for the event: %d", n)
	}
	if n := count(t, d, ""); n != 1 {
		t.Fatalf("total rows: %d", n)
	}
}

func TestRecordRejects(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	rid := uuid.MustParse("00000000-0000-7000-8000-0000000000a1")

	bad := func(mut func(e *audit.Event)) audit.Event {
		e := deployed()
		p := map[string]any{}
		for k, v := range e.Payload.(map[string]any) {
			p[k] = v
		}
		e.Payload = p
		mut(&e)
		return e
	}
	cases := map[string]audit.Event{
		"unregistered name": bad(func(e *audit.Event) { e.Name = "release.unknown" }),
		"class B name":      {Name: "job.failed", Payload: map[string]any{"kind": "k", "attempt": 1, "error_code": "x"}},
		"extra payload field": bad(func(e *audit.Event) {
			e.Payload.(map[string]any)["email"] = "someone@example.invalid"
		}),
		"platform event with a restaurant ID": bad(func(e *audit.Event) { e.RestaurantID = rid }),
		"wrong deployed_by":                   bad(func(e *audit.Event) { e.Payload.(map[string]any)["deployed_by"] = "founder" }),
		"short git sha":                       bad(func(e *audit.Event) { e.Payload.(map[string]any)["git_sha"] = "abc" }),
	}
	for name, e := range cases {
		t.Run(name, func(t *testing.T) {
			err := db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
				_, err := audit.Record(ctx, tx, e)
				return err
			})
			if err == nil {
				t.Fatal("expected an error")
			}
		})
	}
	if n := count(t, d, ""); n != 0 {
		t.Fatalf("%d rows written by rejected events", n)
	}
}

// A registry with a tenant event: the writer's tenant rules.
func TestRecordTenantEvents(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	rid := uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	reg, err := audit.NewRegistry([]audit.Definition{{
		Name: "thing.created", Class: audit.ClassAudit, Version: 1,
		Schema: `{"type":"object","additionalProperties":false,"properties":{"n":{"type":"integer"}}}`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'A')`, rid); err != nil {
		t.Fatal(err)
	}

	// Without a restaurant ID the event is rejected.
	err = db.InTx(ctx, d.Pools.Platform, func(tx pgx.Tx) error {
		_, err := reg.Record(ctx, tx, audit.Event{Name: "thing.created", Payload: map[string]any{"n": 1}})
		return err
	})
	if err == nil {
		t.Fatal("tenant event without a restaurant ID must fail")
	}

	// In a tenant transaction it is written, with actor and target.
	user := uuid.MustParse("00000000-0000-7000-8000-0000000000c1")
	target := uuid.MustParse("00000000-0000-7000-8000-0000000000d1")
	actx := audit.WithActor(ctx, audit.Actor{Kind: "restaurant", UserID: user, Role: "owner", DeviceClass: "mobile"})
	actx = audit.WithSource(actx, "restaurant")
	err = db.InTenantTx(actx, d.Pools.Tenant, db.Scope{RestaurantID: rid}, func(tx pgx.Tx) error {
		_, err := reg.Record(actx, tx, audit.Event{
			Name: "thing.created", RestaurantID: rid, TargetType: "thing", TargetID: target,
			Channel: "in_app_save_and_approve", Payload: map[string]any{"n": 1},
		})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := count(t, d, `WHERE restaurant_id = $1 AND actor_user_id = $2 AND actor_role = 'owner'
		AND device_class = 'mobile' AND target_id = $3 AND channel = 'in_app_save_and_approve'`, rid, user, target); n != 1 {
		t.Fatalf("matching rows: %d", n)
	}
}

// An EitherScope event is written as a platform event and as a tenant event.
func TestRecordEitherScopeEvent(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	rid := uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	reg, err := audit.NewRegistry([]audit.Definition{{
		Name: "thing.happened", Class: audit.ClassAudit, Version: 1, EitherScope: true,
		Schema: `{"type":"object","additionalProperties":false,"properties":{}}`,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'alpha', 'A')`, rid); err != nil {
		t.Fatal(err)
	}
	for _, r := range []uuid.UUID{uuid.Nil, rid} {
		scope := db.Scope{RestaurantID: r, UserID: uuid.MustParse("00000000-0000-7000-8000-0000000000c1")}
		err := db.InTenantTx(ctx, d.Pools.Tenant, scope, func(tx pgx.Tx) error {
			_, err := reg.Record(ctx, tx, audit.Event{Name: "thing.happened", RestaurantID: r})
			return err
		})
		if err != nil {
			t.Fatalf("restaurant %v: %v", r, err)
		}
	}
	if n := count(t, d, `WHERE event_name = 'thing.happened' AND restaurant_id IS NULL`); n != 1 {
		t.Errorf("platform rows: %d", n)
	}
	if n := count(t, d, `WHERE event_name = 'thing.happened' AND restaurant_id = $1`, rid); n != 1 {
		t.Errorf("tenant rows: %d", n)
	}
}

func TestValidateRejectsPlatformAndEitherScope(t *testing.T) {
	err := audit.Validate([]audit.Definition{{Name: "a.b", Class: audit.ClassAudit, Version: 1, Platform: true, EitherScope: true,
		Schema: `{"type":"object","additionalProperties":false,"properties":{}}`}})
	if err == nil {
		t.Fatal("expected an error")
	}
}
