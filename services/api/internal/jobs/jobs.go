// Package jobs holds the background job setup: River in schema "river", the
// insert client the API uses, the worker run loop and the failure events
// (doc 03 §9, doc 09 §4.10).
//
// Rules for every job kind (doc 13 §4):
//
//   - A job is idempotent: running it twice, or twice at once, gives the same
//     end state. It derives its result from database state, uses unique jobs
//     (river.InsertOpts.UniqueOpts) where doc 03 §9 says "unique", and writes
//     nothing outside the database before its transaction commits.
//   - Job args hold identifiers only, never names, emails or text.
//   - A worker treats its args as untrusted input, even for a tenant job:
//     app_tenant can insert river_job rows with any args, kind and state, and
//     the worker (app_platform, BYPASSRLS) runs them. It validates every field
//     and re-derives its state from the database.
//   - River's unique-job index is global. A tenant job with unique options
//     includes restaurant_id in its unique key (UniqueOpts.ByArgs with the
//     restaurant_id field), or it could collide with, and so reveal, another
//     restaurant's job.
//   - A job enqueued in a tenant transaction carries restaurant_id in its
//     args (the TenantArgs interface). Row-level security on river.river_job
//     enforces it.
//     The one exception is notify.auth_email (notify.Queue), which belongs
//     to no restaurant and has its own policy (migrations/river.go).
package jobs

import (
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"

	"github.com/chaosnicky/menuly/services/api/migrations"
)

// TenantArgs is implemented by the args of every job enqueued in a tenant
// transaction. The args serialise the ID as "restaurant_id".
type TenantArgs interface {
	river.JobArgs
	RestaurantID() uuid.UUID
}

// Register adds the job workers that need only the database and returns how
// many it added; there are none yet. A worker that needs the configuration,
// such as notify.auth_email (the mail sender), is added by `menuly worker`.
func Register(w *river.Workers) int { return 0 }

// NewInsertClient returns an insert-only client for the API. Use InsertTx with
// the caller's transaction so the job commits or rolls back with the change.
func NewInsertClient(pool *pgxpool.Pool) (*river.Client[pgx.Tx], error) {
	return river.NewClient(riverpgxv5.New(pool), &river.Config{Schema: migrations.RiverSchema})
}

// CodedError attaches a fixed code to a job error. The code, never the error
// text, is what failure events record (the text may hold personal data).
type CodedError struct {
	code string
	err  error
}

// Coded wraps err with a fixed, lower_snake_case code.
func Coded(code string, err error) error { return &CodedError{code: code, err: err} }

func (e *CodedError) Error() string { return e.code + ": " + e.err.Error() }
func (e *CodedError) Unwrap() error { return e.err }

// Code returns the fixed code.
func (e *CodedError) Code() string { return e.code }

// errorCode returns the code of err or "unknown".
func errorCode(err error) string {
	var ce *CodedError
	if errors.As(err, &ce) {
		return ce.code
	}
	return "unknown"
}
