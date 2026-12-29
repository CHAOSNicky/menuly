package publishing_test

// The queue of the renders (doc 03 §9): a heavy job of another kind does not
// hold up a price, and a first publication does not go before one.

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/chaosnicky/menuly/services/api/internal/audit"
	"github.com/chaosnicky/menuly/services/api/internal/jobs"
	"github.com/chaosnicky/menuly/services/api/internal/livemenu"
	"github.com/chaosnicky/menuly/services/api/internal/publishing"
)

func TestRenderInsertOpts(t *testing.T) {
	t.Parallel()
	for trigger, want := range map[string]struct{ priority, attempts int }{
		"change":    {1, 6}, // a Save, a price, a sold-out mark, a hide
		"restore":   {1, 6},
		"publish":   {3, 6}, // the first publication copies every picture
		"scheduled": {3, 2},
	} {
		got := publishing.RenderArgs{Trigger: trigger}.InsertOpts()
		if got.Queue != jobs.QueuePublishing || got.Priority != want.priority || got.MaxAttempts != want.attempts {
			t.Errorf("%s: queue %q, priority %d, %d attempts", trigger, got.Queue, got.Priority, got.MaxAttempts)
		}
	}
}

// heavyArgs is a job of the default queue that runs until it is let go.
type heavyArgs struct{}

func (heavyArgs) Kind() string { return "test_heavy" }

type heavyWorker struct {
	river.WorkerDefaults[heavyArgs]
	started, release chan struct{}
}

func (w *heavyWorker) Work(ctx context.Context, _ *river.Job[heavyArgs]) error {
	close(w.started)
	select {
	case <-w.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// startWorker runs the worker as `menuly worker` does, until the test ends.
func (r *renderEnv) startWorker(workers *river.Workers) {
	r.t.Helper()
	river.AddWorker(workers, r.worker)
	ctx, cancel := context.WithCancel(audit.WithSource(context.Background(), "worker"))
	done := make(chan error, 1)
	go func() { done <- jobs.Run(ctx, r.d.Pools.Platform, workers, slog.New(slog.DiscardHandler), time.Second) }()
	r.t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			r.t.Error(err)
		}
	})
}

// renderedInOrder waits until n renders are done, and returns the restaurants
// in the order they were taken up.
func (r *renderEnv) renderedInOrder(n int) []string {
	r.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		done := r.rows(`SELECT args->>'restaurant_id' FROM river.river_job
			WHERE kind = 'publishing.render' AND state = 'completed' ORDER BY attempted_at, id`)
		if len(done) >= n {
			return done
		}
		if time.Now().After(deadline) {
			r.t.Fatalf("%d renders done, want %d", len(done), n)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// liveDish publishes the restaurant with one dish and renders it.
func (r *renderEnv) liveDish(rid uuid.UUID, name string) uuid.UUID {
	r.t.Helper()
	dish := r.dish(rid, r.category(rid, "Mains", 0), 0, name)
	r.publish(rid)
	r.exec(`DELETE FROM river.river_job WHERE kind = 'publishing.render'`)
	return dish
}

func TestAPriceRendersBesideAHeavyJob(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	dish := r.liveDish(restA, "Masala Dosa")
	heavy := &heavyWorker{started: make(chan struct{}), release: make(chan struct{})}
	workers := river.NewWorkers()
	river.AddWorker(workers, heavy)
	queue, err := jobs.NewInsertClient(r.d.Pools.Platform)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := queue.Insert(context.Background(), heavyArgs{}, nil); err != nil {
		t.Fatal(err)
	}
	r.startWorker(workers)
	defer close(heavy.release)
	select {
	case <-heavy.started:
	case <-time.After(20 * time.Second):
		t.Fatal("the heavy job did not start")
	}

	r.exec(`UPDATE menu_item_price_entries SET amount_paise = 12300 WHERE item_id = $1`, dish)
	r.changed(restA, r.change(livemenu.KindFast))
	r.renderedInOrder(1)
	if got := r.live(restA); !strings.Contains(got, "12300") {
		t.Errorf("the price is not live: %s", got)
	}
	if n := r.count(`SELECT count(*) FROM river.river_job WHERE kind = 'test_heavy' AND state = 'running'`); n != 1 {
		t.Errorf("the heavy job is not running any more: %d", n)
	}
}

func TestAFirstRenderDoesNotGoBeforeAPrice(t *testing.T) {
	t.Parallel()
	r := newRenderEnv(t)
	dish := r.liveDish(restA, "Masala Dosa")
	r.dish(restB, r.category(restB, "Mains", 0), 0, "Idli")
	r.changed(restB, r.change(livemenu.KindFirst)) // asked for first
	r.exec(`UPDATE menu_item_price_entries SET amount_paise = 12300 WHERE item_id = $1`, dish)
	r.changed(restA, r.change(livemenu.KindFast))
	r.startWorker(river.NewWorkers())
	if got, want := r.renderedInOrder(2), []string{restA.String(), restB.String()}; !slices.Equal(got, want) {
		t.Errorf("rendered %v, want %v", got, want)
	}
}
