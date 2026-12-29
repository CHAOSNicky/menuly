package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivertype"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

// QueuePublishing is the queue of publishing.render alone, so that a heavy job
// of the default queue (the pictures of 60 photos, a slow page of a printed
// menu) does not hold up a price or a sold-out mark (PB-6).
const QueuePublishing = "publishing"

// Run starts the worker on pool (the app_platform pool) and blocks until ctx
// is cancelled and the client has stopped. The queues "default" and
// QueuePublishing each run one job at a time. On cancellation running jobs get softStop to finish; then their
// contexts are cancelled and River retries them after the restart. periodic
// are the jobs River inserts on their schedule; each must have a worker.
func Run(ctx context.Context, pool *pgxpool.Pool, workers *river.Workers, logger *slog.Logger, softStop time.Duration, periodic ...*river.PeriodicJob) error {
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:  migrations.RiverSchema,
		Logger:  slog.New(&jobLogHandler{Handler: logger.Handler()}),
		Workers: workers,
		Queues: map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: 1},
			QueuePublishing: {MaxWorkers: 1}},
		ErrorHandler:    &errorHandler{logger: logger},
		SoftStopTimeout: softStop,
		PeriodicJobs:    periodic,
	})
	if err != nil {
		return fmt.Errorf("create river client: %w", err)
	}
	if err := client.Start(ctx); err != nil {
		return fmt.Errorf("start river client: %w", err)
	}
	<-client.Stopped()
	return nil
}

// errorHandler logs the failure events of doc 09 §4.10.
type errorHandler struct{ logger *slog.Logger }

func (h *errorHandler) HandleError(ctx context.Context, job *rivertype.JobRow, err error) *river.ErrorHandlerResult {
	h.log(ctx, job, errorCode(err))
	return nil
}

func (h *errorHandler) HandlePanic(ctx context.Context, job *rivertype.JobRow, _ any, _ string) *river.ErrorHandlerResult {
	h.log(ctx, job, "panic")
	return nil
}

// log writes job.failed, and job.discarded when this was the last attempt.
// It never writes the error text or the job args.
func (h *errorHandler) log(ctx context.Context, job *rivertype.JobRow, code string) {
	attrs := []slog.Attr{
		slog.String("kind", job.Kind),
		slog.Int("attempt", job.Attempt),
		slog.String("error_code", code),
	}
	if id, ok := restaurantID(job.EncodedArgs); ok {
		attrs = append(attrs, slog.String("restaurant_id", id.String()))
	}
	audit.LogEvent(ctx, h.logger, "job.failed", attrs...)
	if job.Attempt >= job.MaxAttempts {
		audit.LogEvent(ctx, h.logger, "job.discarded", attrs...)
	}
}

// restaurantID reads restaurant_id from job args, if present and valid.
func restaurantID(encoded []byte) (uuid.UUID, bool) {
	var a struct {
		RestaurantID string `json:"restaurant_id"`
	}
	if json.Unmarshal(encoded, &a) != nil {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(a.RestaurantID)
	return id, err == nil
}

// jobLogHandler wraps the logger given to River. River logs a failed job's
// error text and panic value, which may hold personal data (doc 03 §10); for
// the executor's lines they are replaced. The failure itself is recorded by
// errorHandler with a fixed code.
type jobLogHandler struct{ slog.Handler }

func (h *jobLogHandler) Handle(ctx context.Context, r slog.Record) error {
	if !strings.HasPrefix(r.Message, "jobexecutor.") {
		return h.Handler.Handle(ctx, r)
	}
	clean := slog.NewRecord(r.Time, r.Level, r.Message, r.PC)
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "error", "err", "panic_val", "trace":
			a = slog.String(a.Key, "[redacted]")
		}
		clean.AddAttrs(a)
		return true
	})
	return h.Handler.Handle(ctx, clean)
}

func (h *jobLogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &jobLogHandler{Handler: h.Handler.WithAttrs(attrs)}
}

func (h *jobLogHandler) WithGroup(name string) slog.Handler {
	return &jobLogHandler{Handler: h.Handler.WithGroup(name)}
}
