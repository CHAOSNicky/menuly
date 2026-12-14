package httpx

import (
	"context"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"github.com/chaosnicky/menuly/services/api/internal/platform/ids"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
)

// RequestIDHeader carries the request ID in responses. A value sent by the
// client is ignored: the ID is generated here, so a client cannot forge log
// correlation.
const RequestIDHeader = "X-Request-Id"

// NewRouter returns a chi router with the platform middleware, in this order:
// request ID, access log, panic recovery. Recovery is innermost so that the
// access log records the 500 of a panicking handler. Unknown paths and wrong
// methods are answered with problem details.
func NewRouter(logger *slog.Logger) chi.Router {
	r := chi.NewRouter()
	r.Use(requestID(logger), accessLog(logger), recoverPanic(logger))
	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		writeProblem(w, req, Problem{Status: http.StatusNotFound, Code: "not_found"})
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, req *http.Request) {
		writeProblem(w, req, Problem{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed"})
	})
	return r
}

// requestID generates the request ID and puts it, with the logger, in the
// request context and the response header.
func requestID(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id := ids.New().String()
			w.Header().Set(RequestIDHeader, id)
			ctx := logging.WithRequestID(r.Context(), id)
			ctx = context.WithValue(ctx, loggerKey{}, logger)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// accessLog writes one line per request: method, route pattern, status and
// duration. Neither the query string nor the concrete path is logged, so
// tokens and identifiers in URLs never reach the logs (doc 03 §10).
func accessLog(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			route := "unmatched"
			if rc := chi.RouteContext(r.Context()); rc != nil && rc.RoutePattern() != "" {
				route = rc.RoutePattern()
			}
			status := ww.Status()
			if status == 0 {
				status = http.StatusOK
			}
			logger.InfoContext(r.Context(), "request",
				"method", r.Method, "route", route, "status", status,
				"duration_ms", time.Since(start).Milliseconds())
		})
	}
}

// recoverPanic turns a panic into a 500 problem. The response holds no detail;
// the log line has the panic value and the stack.
func recoverPanic(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				rec := recover()
				if rec == nil {
					return
				}
				if rec == http.ErrAbortHandler { //nolint:errorlint // sentinel panic value, compared by identity as net/http does
					panic(rec)
				}
				logger.ErrorContext(r.Context(), "panic recovered", "panic", rec, "stack", string(debug.Stack()))
				writeProblem(w, r, Problem{Status: http.StatusInternalServerError, Code: "internal"})
			}()
			next.ServeHTTP(w, r)
		})
	}
}
