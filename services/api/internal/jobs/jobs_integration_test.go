package jobs_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
	"github.com/chaosnicky/menuly/services/api/internal/platform/logging"
	"github.com/chaosnicky/menuly/services/api/migrations"
)

var (
	restA = uuid.MustParse("00000000-0000-7000-8000-0000000000a1")
	restB = uuid.MustParse("00000000-0000-7000-8000-0000000000b1")
)

// Test-only job kinds.

type countArgs struct {
	Restaurant uuid.UUID `json:"restaurant_id"`
}

func (countArgs) Kind() string              { return "test_count" }
func (a countArgs) RestaurantID() uuid.UUID { return a.Restaurant }

type countWorker struct {
	river.WorkerDefaults[countArgs]
	runs *atomic.Int32
}

func (w *countWorker) Work(context.Context, *river.Job[countArgs]) error {
	w.runs.Add(1)
	return nil
}

type failArgs struct {
	Restaurant uuid.UUID `json:"restaurant_id"`
}

func (failArgs) Kind() string              { return "test_fail" }
func (a failArgs) RestaurantID() uuid.UUID { return a.Restaurant }

type failWorker struct{ river.WorkerDefaults[failArgs] }

func (failWorker) Work(context.Context, *river.Job[failArgs]) error {
	return jobs.Coded("boom_code", errors.New("secret text: person@example.invalid"))
}

type blockArgs struct {
	Restaurant uuid.UUID `json:"restaurant_id"`
}

func (blockArgs) Kind() string              { return "test_block" }
func (a blockArgs) RestaurantID() uuid.UUID { return a.Restaurant }

// blockWorker blocks until its context is cancelled on the first run and
// completes on later runs.
type blockWorker struct {
	river.WorkerDefaults[blockArgs]
	started chan struct{}
	runs    atomic.Int32
}

func (w *blockWorker) Work(ctx context.Context, _ *river.Job[blockArgs]) error {
	if w.runs.Add(1) == 1 {
		close(w.started)
		<-ctx.Done()
		return ctx.Err()
	}
	return nil
}

type noRestaurantArgs struct{}

func (noRestaurantArgs) Kind() string { return "test_norestaurant" }

type safeBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *safeBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *safeBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// startRun runs jobs.Run in the background and returns its stop function.
func startRun(t *testing.T, d *dbtest.DB, workers *river.Workers, logs *safeBuffer, softStop time.Duration) (stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- jobs.Run(ctx, d.Pools.Platform, workers, logging.New(logs, "test", "v1"), softStop) }()
	var once sync.Once
	var result error
	stop = func() error {
		once.Do(func() {
			cancel()
			select {
			case result = <-done:
			case <-time.After(20 * time.Second):
				result = errors.New("Run did not return")
			}
		})
		return result
	}
	t.Cleanup(func() { _ = stop() })
	return stop
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func insertTenantJob(t *testing.T, d *dbtest.DB, restaurant uuid.UUID, args river.JobArgs) (int64, error) {
	t.Helper()
	client, err := jobs.NewInsertClient(d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	var id int64
	err = db.InTenantTx(context.Background(), d.Pools.Tenant, db.TenantScope{RestaurantID: restaurant}, func(tx pgx.Tx) error {
		res, err := client.InsertTx(context.Background(), tx, args, nil)
		if err != nil {
			return err
		}
		id = res.Job.ID
		return nil
	})
	return id, err
}

func TestEnqueueInTenantTxRunsOnce(t *testing.T) {
	d := dbtest.New(t)
	var runs atomic.Int32
	workers := river.NewWorkers()
	river.AddWorker(workers, &countWorker{runs: &runs})
	stop := startRun(t, d, workers, &safeBuffer{}, time.Second)

	if _, err := insertTenantJob(t, d, restA, countArgs{Restaurant: restA}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the job to run", func() bool { return runs.Load() >= 1 })
	time.Sleep(1500 * time.Millisecond) // a second run would show up by now
	if got := runs.Load(); got != 1 {
		t.Fatalf("job ran %d times, want 1", got)
	}
	if err := stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestEnqueueRolledBackRunsNothing(t *testing.T) {
	d := dbtest.New(t)
	var runs atomic.Int32
	workers := river.NewWorkers()
	river.AddWorker(workers, &countWorker{runs: &runs})
	stop := startRun(t, d, workers, &safeBuffer{}, time.Second)

	client, err := jobs.NewInsertClient(d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("boom")
	err = db.InTenantTx(context.Background(), d.Pools.Tenant, db.TenantScope{RestaurantID: restA}, func(tx pgx.Tx) error {
		if _, err := client.InsertTx(context.Background(), tx, countArgs{Restaurant: restA}, nil); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	time.Sleep(1500 * time.Millisecond)
	if runs.Load() != 0 {
		t.Fatalf("a rolled-back job ran %d times", runs.Load())
	}
	var n int
	if err := d.Admin.QueryRow(context.Background(), `SELECT count(*) FROM river.river_job`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("rows in river_job: %d, %v", n, err)
	}
	_ = stop()
}

func TestFailingJobLogsJobFailed(t *testing.T) {
	d := dbtest.New(t)
	workers := river.NewWorkers()
	river.AddWorker(workers, &failWorker{})
	logs := &safeBuffer{}
	stop := startRun(t, d, workers, logs, time.Second)

	client, err := jobs.NewInsertClient(d.Pools.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	err = db.InTenantTx(context.Background(), d.Pools.Tenant, db.TenantScope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := client.InsertTx(context.Background(), tx, failArgs{Restaurant: restA}, &river.InsertOpts{MaxAttempts: 1})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, "job.discarded", func() bool { return strings.Contains(logs.String(), `"event":"job.discarded"`) })
	_ = stop()

	var failed, discarded map[string]any
	for _, line := range strings.Split(logs.String(), "\n") {
		var m map[string]any
		if json.Unmarshal([]byte(line), &m) != nil {
			continue
		}
		switch m["event"] {
		case "job.failed":
			failed = m
		case "job.discarded":
			discarded = m
		}
	}
	for name, m := range map[string]map[string]any{"job.failed": failed, "job.discarded": discarded} {
		if m == nil {
			t.Fatalf("no %s line in %s", name, logs.String())
		}
		if m["kind"] != "test_fail" || m["attempt"] != float64(1) || m["error_code"] != "boom_code" || m["restaurant_id"] != restA.String() {
			t.Errorf("%s: %v", name, m)
		}
	}
	if strings.Contains(logs.String(), "person@example.invalid") || strings.Contains(logs.String(), "secret text") {
		t.Fatalf("the error text reached the log: %s", logs.String())
	}
}

func TestWorkerStopDoesNotLoseRunningJob(t *testing.T) {
	d := dbtest.New(t)
	bw := &blockWorker{started: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, bw)
	stop := startRun(t, d, workers, &safeBuffer{}, 100*time.Millisecond)

	id, err := insertTenantJob(t, d, restA, blockArgs{Restaurant: restA})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case <-bw.started:
	case <-time.After(15 * time.Second):
		t.Fatal("the job did not start")
	}
	start := time.Now()
	if err := stop(); err != nil { // soft stop 100 ms, then the job's context is cancelled
		t.Fatalf("Run: %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Fatalf("Run took %v", time.Since(start))
	}

	var state string
	if err := d.Admin.QueryRow(context.Background(), `SELECT state::text FROM river.river_job WHERE id = $1`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	if state != "retryable" && state != "available" {
		t.Fatalf("state after the stop = %q, want retryable or available", state)
	}

	// After the restart the job runs to completion. The default retry delay
	// would be seconds long; bring it forward so the test does not wait.
	if _, err := d.Admin.Exec(context.Background(), `UPDATE river.river_job SET scheduled_at = now() WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	stop2 := startRun(t, d, workers, &safeBuffer{}, time.Second)
	waitFor(t, "the second run to complete the job", func() bool {
		var s string
		_ = d.Admin.QueryRow(context.Background(), `SELECT state::text FROM river.river_job WHERE id = $1`, id).Scan(&s)
		return s == "completed"
	})
	if got := bw.runs.Load(); got != 2 {
		t.Errorf("job body ran %d times, want 2 (one cancelled, one completed)", got)
	}
	_ = stop2()
}

func TestRiverUpIsIdempotent(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	for i := 0; i < 2; i++ {
		if err := d.RiverUp(ctx); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	_ = migrations.RiverUp // the production entry point is exercised by dbtest

	insert := `INSERT INTO river.river_job (kind, args) VALUES ('test_x', $1::jsonb)`
	args := `{"restaurant_id": "` + restA.String() + `"}`
	if err := db.InTenantTx(ctx, d.Pools.Tenant, db.TenantScope{RestaurantID: restA}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, insert, args)
		return err
	}); err != nil {
		t.Fatalf("app_tenant cannot insert: %v", err)
	}
	_, err := d.Pools.Public.Exec(ctx, insert, args)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
		t.Fatalf("app_public insert: %v, want SQLSTATE 42501", err)
	}
}

func TestTenantCannotTouchOtherRestaurantsJobs(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	platformClient, err := jobs.NewInsertClient(d.Pools.Platform)
	if err != nil {
		t.Fatal(err)
	}
	res, err := platformClient.Insert(ctx, countArgs{Restaurant: restB}, nil)
	if err != nil {
		t.Fatal(err)
	}
	jobB := res.Job.ID

	err = db.InTenantTx(ctx, d.Pools.Tenant, db.TenantScope{RestaurantID: restA}, func(tx pgx.Tx) error {
		var n int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM river.river_job WHERE id = $1`, jobB).Scan(&n); err != nil {
			return err
		}
		if n != 0 {
			t.Errorf("tenant A sees %d jobs of B", n)
		}
		tag, err := tx.Exec(ctx, `UPDATE river.river_job SET priority = 4 WHERE id = $1`, jobB)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 0 {
			t.Errorf("tenant A updated %d jobs of B", tag.RowsAffected())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := insertTenantJob(t, d, restA, countArgs{Restaurant: restB}); err == nil {
		t.Fatal("tenant A enqueued a job for B")
	}
	var priority int
	if err := d.Admin.QueryRow(ctx, `SELECT priority FROM river.river_job WHERE id = $1`, jobB).Scan(&priority); err != nil || priority == 4 {
		t.Fatalf("B's job priority = %d, err %v", priority, err)
	}
}

func TestTenantJobRequiresRestaurantID(t *testing.T) {
	d := dbtest.New(t)
	if _, err := insertTenantJob(t, d, restA, noRestaurantArgs{}); err == nil {
		t.Fatal("a tenant job without restaurant_id was accepted")
	}
}

// A job row whose restaurant_id is not a UUID (written by the platform, which
// the policy does not check) must not make every tenant query on river_job fail.
func TestMalformedRestaurantIDDoesNotBreakTenantQueries(t *testing.T) {
	d := dbtest.New(t)
	ctx := context.Background()
	if _, err := d.Pools.Platform.Exec(ctx, `INSERT INTO river.river_job (kind, args) VALUES ('test_x', '{"restaurant_id": "not-a-uuid"}'::jsonb)`); err != nil {
		t.Fatal(err)
	}
	err := db.InTenantTx(ctx, d.Pools.Tenant, db.TenantScope{RestaurantID: restA}, func(tx pgx.Tx) error {
		var n int
		return tx.QueryRow(ctx, `SELECT count(*) FROM river.river_job`).Scan(&n)
	})
	if err != nil {
		t.Fatalf("tenant query failed on a malformed row: %v", err)
	}
}
