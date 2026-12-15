package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/chaosnicky/menuly/services/api/internal/platform/buildinfo"
	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// Registry is a validated set of event definitions with compiled schemas.
type Registry struct {
	defs     map[string]Definition
	compiled map[string]*jsonschema.Schema
}

// NewRegistry validates defs and compiles their schemas.
func NewRegistry(defs []Definition) (*Registry, error) {
	compiled, err := compile(defs)
	if err != nil {
		return nil, err
	}
	r := &Registry{defs: make(map[string]Definition, len(defs)), compiled: compiled}
	for _, d := range defs {
		r.defs[d.Name] = d
	}
	return r, nil
}

// Default is the registry of this application. A schema that does not
// compile panics at start-up; Validate reports it first in CI.
var Default = mustRegistry(definitions)

func mustRegistry(defs []Definition) *Registry {
	r, err := NewRegistry(defs)
	if err != nil {
		panic("audit: event registry is invalid: " + err.Error())
	}
	return r
}

// Actor says who acted. The zero value means the system.
type Actor struct {
	Kind        string // internal | restaurant | system
	UserID      uuid.UUID
	Role        string
	DeviceClass string // mobile | tablet | desktop
}

type ctxKey int

const (
	keyActor ctxKey = iota
	keySource
)

// WithActor returns a context that Record reads the actor from.
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, keyActor, a)
}

// ActorFrom returns the actor set by WithActor.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(keyActor).(Actor)
	return a, ok
}

// WithSource returns a context that names the application writing events:
// admin, restaurant, public, worker or cli.
func WithSource(ctx context.Context, app string) context.Context {
	return context.WithValue(ctx, keySource, app)
}

// Event is one domain event to record.
type Event struct {
	Name          string
	RestaurantID  uuid.UUID // zero for platform events
	TargetType    string
	TargetID      uuid.UUID
	Channel       string
	CorrelationID uuid.UUID
	Payload       any
}

// Record validates e against the registry and writes it to audit_logs in tx,
// so the event commits or rolls back with the change it describes. It returns
// the event's ID. Unregistered names, class B names, a restaurant ID on a
// platform event, a missing restaurant ID on a tenant event (an EitherScope
// event takes either) and a payload
// that fails its schema are rejected, and nothing is written.
func (r *Registry) Record(ctx context.Context, tx pgx.Tx, e Event) (uuid.UUID, error) {
	def, ok := r.defs[e.Name]
	switch {
	case !ok:
		return uuid.Nil, fmt.Errorf("audit: event %q is not registered", e.Name)
	case def.Class != ClassAudit:
		return uuid.Nil, fmt.Errorf("audit: event %q is class %s and is logged, not recorded", e.Name, def.Class)
	case def.EitherScope: // with or without a restaurant ID
	case def.Platform && e.RestaurantID != uuid.Nil:
		return uuid.Nil, fmt.Errorf("audit: platform event %q must not carry a restaurant ID", e.Name)
	case !def.Platform && e.RestaurantID == uuid.Nil:
		return uuid.Nil, fmt.Errorf("audit: event %q needs a restaurant ID", e.Name)
	}

	raw, err := r.validatePayload(e.Name, e.Payload)
	if err != nil {
		return uuid.Nil, err
	}

	actor, _ := ctx.Value(keyActor).(Actor)
	if actor.Kind == "" {
		actor.Kind = "system"
	}
	source, _ := ctx.Value(keySource).(string)
	if source == "" {
		source = "cli"
	}

	id := ids.New()
	_, err = tx.Exec(ctx, `INSERT INTO audit_logs
		(event_id, event_name, event_version, restaurant_id, actor_kind, actor_user_id, actor_role,
		 source_app, device_class, request_id, correlation_id, target_type, target_id, channel,
		 app_version, payload)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`,
		id, def.Name, def.Version, nullUUID(e.RestaurantID), actor.Kind, nullUUID(actor.UserID), nullText(actor.Role),
		source, nullText(actor.DeviceClass), nullText(logging.RequestID(ctx)), nullUUID(e.CorrelationID),
		nullText(e.TargetType), nullUUID(e.TargetID), nullText(e.Channel),
		buildinfo.Version, raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("audit: write event %q: %w", e.Name, err)
	}
	return id, nil
}

// validatePayload marshals payload (nil is {}) and checks it against the
// schema of the registered event name. It returns the JSON.
func (r *Registry) validatePayload(name string, payload any) ([]byte, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("audit: event %q payload: %w", name, err)
	}
	if payload == nil {
		raw = []byte("{}")
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("audit: event %q payload: %w", name, err)
	}
	if err := r.compiled[name].Validate(doc); err != nil {
		return nil, fmt.Errorf("audit: event %q payload does not match its schema: %w", name, err)
	}
	return raw, nil
}

// Record records e in the default registry.
func Record(ctx context.Context, tx pgx.Tx, e Event) (uuid.UUID, error) {
	return Default.Record(ctx, tx, e)
}

// LogEvent writes a class B event, or the log form of an AlsoLogged event, as
// a structured log line with event=<name>.
// Under `go test` it panics for an unregistered or class A name, and for
// attributes that do not match the event's schema, so a typo fails a test
// instead of producing a log line nobody finds.
func LogEvent(ctx context.Context, logger *slog.Logger, name string, attrs ...slog.Attr) {
	if testing.Testing() {
		def, ok := Default.defs[name]
		if !ok || (def.Class != ClassLog && !def.AlsoLogged) {
			panic(fmt.Sprintf("audit.LogEvent: %q is not a registered class B (or AlsoLogged) event", name))
		}
		payload := make(map[string]any, len(attrs))
		for _, a := range attrs {
			payload[a.Key] = a.Value.Resolve().Any()
		}
		if _, err := Default.validatePayload(name, payload); err != nil {
			panic("audit.LogEvent: " + err.Error())
		}
	}
	args := make([]any, 0, len(attrs)+1)
	args = append(args, slog.String("event", name))
	for _, a := range attrs {
		args = append(args, a)
	}
	logger.InfoContext(ctx, name, args...)
}

func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}
