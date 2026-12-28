package ordering

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/chaosnicky/menuly/services/api/internal/identity"
	"github.com/chaosnicky/menuly/services/api/internal/platform/db"
	"github.com/chaosnicky/menuly/services/api/internal/platform/dbtest"
)

var (
	settleRest  = uuid.MustParse("00000000-0000-7000-8000-0000000000c1")
	settleT0    = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	settleTable = uuid.MustParse("00000000-0000-7000-8000-0000000000c2")
)

type settleFx struct {
	t     *testing.T
	d     *dbtest.DB
	s     *Service
	user  uuid.UUID
	names map[uuid.UUID]string
	ids   map[string]uuid.UUID
}

func newSettleFx(t *testing.T) *settleFx {
	t.Helper()
	d := dbtest.New(t)
	f := &settleFx{t: t, d: d, user: uuid.New(), names: map[uuid.UUID]string{}, ids: map[string]uuid.UUID{},
		s: &Service{Pool: d.Pools.Tenant, Keys: identity.DeriveKeys("CHANGE_ME_TEST_SESSION_KEY", "CHANGE_ME_TEST_TOTP_KEY")}}
	f.exec(`INSERT INTO restaurants (id, slug, display_name) VALUES ($1, 'charlie', 'Test charlie')`, settleRest)
	f.exec(`INSERT INTO users (id, email, full_name, kind, status) VALUES ($1, 'settle@example.test', 'Test User', 'restaurant', 'active')`, f.user)
	f.exec(`INSERT INTO dining_tables (id, restaurant_id, label, qr_code) VALUES ($1, $2, 'Table 4', 'aaaaaaaaaaaa')`, settleTable, settleRest)
	f.exec(`INSERT INTO order_feed (restaurant_id) VALUES ($1)`, settleRest)
	return f
}

func (f *settleFx) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Admin.Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%s: %v", sql, err)
	}
}

// phone adds a phone in state; times are offsets from settleT0 (nil: none).
type phoneSeed struct {
	name                      string
	state                     string
	waiting, asked, connected *time.Duration
}

func at(d time.Duration) *time.Duration { return &d }

func tm(d *time.Duration) any {
	if d == nil {
		return nil
	}
	return settleT0.Add(*d)
}

// visit opens a visit and returns it.
func (f *settleFx) visit() uuid.UUID {
	id := uuid.New()
	f.exec(`INSERT INTO table_visits (id, restaurant_id, table_id, opened_by, opened_at) VALUES ($1, $2, $3, $4, $5)`,
		id, settleRest, settleTable, f.user, settleT0)
	return id
}

func (f *settleFx) phone(visit uuid.UUID, p phoneSeed) uuid.UUID {
	f.t.Helper()
	id := uuid.New()
	var v any
	if p.state == "connected" {
		v = visit
	}
	f.exec(`INSERT INTO visit_devices (id, restaurant_id, table_id, visit_id, key_hash, state, pin_round, waiting_since, asked_at, connected_at, created_at)
		VALUES ($1, $2, $3, $4, sha256(convert_to($5, 'UTF8')), $6, 1, $7, $8, $9, $10)`,
		id, settleRest, settleTable, v, p.name, p.state, tm(p.waiting), tm(p.asked), tm(p.connected), settleT0)
	f.names[id], f.ids[p.name] = p.name, id
	return id
}

// order gives the phone a waiting order of one line.
func (f *settleFx) order(phone uuid.UUID) {
	f.t.Helper()
	var menu, cat, item uuid.UUID
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id FROM menus WHERE restaurant_id = $1`, settleRest).Scan(&menu); err != nil {
		menu, cat = uuid.New(), uuid.New()
		f.exec(`INSERT INTO menus (id, restaurant_id) VALUES ($1, $2)`, menu, settleRest)
		f.exec(`INSERT INTO menu_categories (id, restaurant_id, menu_id, name_en, sort_order) VALUES ($1, $2, $3, 'Mains', 1)`, cat, settleRest, menu)
		item = uuid.New()
		tx, err := f.d.Admin.Begin(context.Background())
		if err != nil {
			f.t.Fatal(err)
		}
		if _, err := tx.Exec(context.Background(), `INSERT INTO menu_items (id, restaurant_id, category_id, sort_order) VALUES ($1, $2, $3, 1)`, item, settleRest, cat); err != nil {
			f.t.Fatal(err)
		}
		if _, err := tx.Exec(context.Background(), `INSERT INTO menu_item_price_entries (id, restaurant_id, item_id, amount_paise, sort_order) VALUES ($1, $2, $3, 100, 1)`, uuid.New(), settleRest, item); err != nil {
			f.t.Fatal(err)
		}
		if err := tx.Commit(context.Background()); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT id FROM menu_items WHERE restaurant_id = $1`, settleRest).Scan(&item); err != nil {
		f.t.Fatal(err)
	}
	order := uuid.New()
	f.exec(`INSERT INTO orders (id, restaurant_id, source, placed_at, table_id, device_id) VALUES ($1, $2, 'table', $3, $4, $5)`,
		order, settleRest, settleT0, settleTable, phone)
	f.exec(`INSERT INTO order_lines (id, restaurant_id, order_id, position, item_id, item_name_en, names, unit_paise, quantity, state)
		VALUES ($1, $2, $3, 1, $4, 'Idli', '{}', 100, 1, 'waiting_for_table')`, uuid.New(), settleRest, order, item)
}

// settle runs the table's rules at settleT0 + d, as a diner.
func (f *settleFx) settle(d time.Duration) {
	f.t.Helper()
	ctx := context.Background()
	err := db.InDinerTx(ctx, f.d.Pools.Tenant, settleRest, func(tx pgx.Tx) error {
		ch := newChanges()
		row, err := lockTable(ctx, tx, settleRest, settleTable)
		if err != nil {
			return err
		}
		if err := f.s.settle(ctx, tx, settleRest, row, settleT0.Add(d), ch); err != nil {
			return err
		}
		return ch.stamp(ctx, tx, settleRest)
	})
	if err != nil {
		f.t.Fatalf("settle at %v: %v", d, err)
	}
}

// state lists every phone as name=state, the asked one with * and the main
// phone with !, and the cancelled lines per phone with x.
func (f *settleFx) state() string {
	f.t.Helper()
	rows, err := f.d.Admin.Query(context.Background(), `
SELECT d.id, d.state || CASE WHEN d.state = 'asking_main_phone' AND d.asked_at IS NOT NULL THEN '*' ELSE '' END
  || CASE WHEN v.main_phone_id = d.id THEN '!' ELSE '' END
  || CASE WHEN EXISTS (SELECT 1 FROM orders o JOIN order_lines l ON l.order_id = o.id WHERE o.device_id = d.id AND l.state = 'cancelled') THEN ' x' ELSE '' END
FROM visit_devices d LEFT JOIN table_visits v ON v.id = d.visit_id OR (v.table_id = d.table_id AND v.state = 'open')`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var s string
		if err := rows.Scan(&id, &s); err != nil {
			f.t.Fatal(err)
		}
		out = append(out, f.names[id]+"="+s)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

func (f *settleFx) main(visit, phone uuid.UUID) {
	f.exec(`UPDATE table_visits SET main_phone_id = $2 WHERE id = $1`, visit, phone)
}

func TestSettle(t *testing.T) {
	for _, c := range []struct {
		name  string
		setup func(f *settleFx)
		at    time.Duration
		want  string
	}{
		{"a waiting phone older than 15 minutes expires and its order is cancelled", func(f *settleFx) {
			f.order(f.phone(uuid.Nil, phoneSeed{name: "a", state: "waiting_for_pin", waiting: at(0)}))
		}, 15 * time.Minute, "a=expired x"},
		{"a younger one waits", func(f *settleFx) {
			f.order(f.phone(uuid.Nil, phoneSeed{name: "a", state: "waiting_for_pin", waiting: at(0)}))
		}, 15*time.Minute - time.Second, "a=waiting_for_pin"},
		{"an unanswered question after 30 seconds: a new PIN", func(f *settleFx) {
			v := f.visit()
			f.main(v, f.phone(v, phoneSeed{name: "m", state: "connected", connected: at(0)}))
			f.phone(v, phoneSeed{name: "a", state: "asking_main_phone", waiting: at(0), asked: at(0)})
		}, 30 * time.Second, "a=waiting_for_pin, m=connected!"},
		{"and with 4 already waiting it is turned away", func(f *settleFx) {
			v := f.visit()
			f.main(v, f.phone(v, phoneSeed{name: "m", state: "connected", connected: at(0)}))
			for i := range 4 {
				f.phone(v, phoneSeed{name: fmt.Sprintf("w%d", i), state: "waiting_for_pin", waiting: at(0)})
			}
			f.order(f.phone(v, phoneSeed{name: "a", state: "asking_main_phone", waiting: at(0), asked: at(0)}))
		}, 30 * time.Second, "a=turned_away x, m=connected!, w0=waiting_for_pin, w1=waiting_for_pin, w2=waiting_for_pin, w3=waiting_for_pin"},
		{"the next phone of the queue is asked, oldest first", func(f *settleFx) {
			v := f.visit()
			f.main(v, f.phone(v, phoneSeed{name: "m", state: "connected", connected: at(0)}))
			f.phone(v, phoneSeed{name: "young", state: "asking_main_phone", waiting: at(2 * time.Second)})
			f.phone(v, phoneSeed{name: "old", state: "asking_main_phone", waiting: at(time.Second)})
		}, 3 * time.Second, "m=connected!, old=asking_main_phone*, young=asking_main_phone"},
		{"without a main phone the oldest connected one follows", func(f *settleFx) {
			v := f.visit()
			f.phone(v, phoneSeed{name: "late", state: "connected", connected: at(time.Minute)})
			f.phone(v, phoneSeed{name: "early", state: "connected", connected: at(0)})
		}, 2 * time.Minute, "early=connected!, late=connected"},
		{"with none connected the queue waits for a PIN, the first 4 places", func(f *settleFx) {
			v := f.visit()
			for i := range 5 {
				p := f.phone(v, phoneSeed{name: fmt.Sprintf("q%d", i), state: "asking_main_phone", waiting: at(time.Duration(i) * time.Second)})
				f.order(p)
			}
		}, 10 * time.Second, "q0=waiting_for_pin, q1=waiting_for_pin, q2=waiting_for_pin, q3=waiting_for_pin, q4=turned_away x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newSettleFx(t)
			c.setup(f)
			f.settle(c.at)
			if got := f.state(); got != c.want {
				t.Fatalf("\n got %s\nwant %s", got, c.want)
			}
		})
	}
}

// A table nobody touched for an hour ends as one settled every few seconds.
func TestSettleAfterAGap(t *testing.T) {
	setup := func(f *settleFx) {
		v := f.visit()
		f.main(v, f.phone(v, phoneSeed{name: "m", state: "connected", connected: at(0)}))
		f.order(f.phone(v, phoneSeed{name: "a", state: "asking_main_phone", waiting: at(0), asked: at(0)}))
		f.order(f.phone(v, phoneSeed{name: "b", state: "asking_main_phone", waiting: at(time.Second)}))
		f.order(f.phone(v, phoneSeed{name: "c", state: "waiting_for_pin", waiting: at(0)}))
	}
	gap := newSettleFx(t)
	setup(gap)
	gap.settle(time.Hour)

	steps := newSettleFx(t)
	setup(steps)
	for d := 5 * time.Second; d <= time.Hour; d += 5 * time.Second {
		if d%(5*time.Minute) == 0 || d < 2*time.Minute {
			steps.settle(d)
		}
	}
	steps.settle(time.Hour)
	if gap.state() != steps.state() {
		t.Fatalf("gap   %s\nsteps %s", gap.state(), steps.state())
	}
	if want := "a=expired x, b=expired x, c=expired x, m=connected!"; gap.state() != want {
		t.Fatalf("got %s, want %s", gap.state(), want)
	}
}

// Twenty writers at once: a reader that asks for what is newer than the last
// number it saw sees every change once.
func TestFeedNumbersInCommitOrder(t *testing.T) {
	f := newSettleFx(t)
	ctx := context.Background()
	const writers = 20
	var wg sync.WaitGroup
	done := make(chan struct{})
	seen := map[uuid.UUID]int{}
	read := make(chan struct{})
	go func() {
		defer close(read)
		var since int64
		for {
			finished := false
			select {
			case <-done:
				finished = true
			default:
			}
			rows, err := f.d.Admin.Query(ctx, `SELECT id, change_no FROM visit_devices WHERE restaurant_id = $1 AND change_no > $2 ORDER BY change_no`, settleRest, since)
			if err != nil {
				t.Error(err)
				return
			}
			for rows.Next() {
				var id uuid.UUID
				var n int64
				if err := rows.Scan(&id, &n); err != nil {
					t.Error(err)
					return
				}
				seen[id]++
				since = max(since, n)
			}
			rows.Close()
			if finished {
				return
			}
		}
	}()
	for i := range writers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := db.InDinerTx(ctx, f.d.Pools.Tenant, settleRest, func(tx pgx.Tx) error {
				id := uuid.New()
				if _, err := tx.Exec(ctx, `INSERT INTO visit_devices (id, restaurant_id, table_id, key_hash, state, waiting_since, created_at)
					VALUES ($1, $2, $3, sha256(convert_to($4, 'UTF8')), 'waiting_for_pin', now(), now())`,
					id, settleRest, settleTable, fmt.Sprint(i)); err != nil {
					return err
				}
				ch := newChanges()
				ch.device(id)
				return ch.stamp(ctx, tx, settleRest)
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	close(done)
	<-read
	if len(seen) != writers {
		t.Fatalf("saw %d of %d changes", len(seen), writers)
	}
	for id, n := range seen {
		if n != 1 {
			t.Errorf("%s seen %d times", id, n)
		}
	}
}
