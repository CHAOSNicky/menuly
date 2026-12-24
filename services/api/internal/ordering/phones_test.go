package ordering_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// floor is one table of alpha with a dish, ordering on and a waiter.
type floor struct {
	*env
	table  uuid.UUID
	code   string
	dish   seededDish
	waiter *client
	owner  *client
}

func newFloor(t *testing.T) *floor {
	t.Helper()
	e := newEnv(t)
	f := &floor{env: e}
	f.owner = e.restaurantUser(restA, "owner") // before the table, which would make one
	f.table, f.code = e.table(restA, "Table 4")
	f.dish = e.dish(restA, dishSpec{name: "Idli"})
	f.waiter = e.restaurantUser(restA, "staff")
	f.route("staff_first")
	return f
}

// route switches ordering on with the given order route.
func (f *floor) route(route string) {
	f.exec(`INSERT INTO ordering_settings (restaurant_id, ordering_on, order_route) VALUES ($1, true, $2)
		ON CONFLICT (restaurant_id) DO UPDATE SET ordering_on = true, order_route = $2`, restA, route)
}

func newKey() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (f *floor) line() map[string]any {
	return map[string]any{"item_id": f.dish.item, "price_entry_id": f.dish.entry, "quantity": 1, "takeaway": false}
}

func (f *floor) orderBody(id uuid.UUID, code string, lines ...map[string]any) map[string]any {
	if len(lines) == 0 {
		lines = []map[string]any{f.line()}
	}
	return map[string]any{"table_code": code, "client_order_id": id, "lines": lines}
}

// send posts an order of the phone with key at the floor's table.
func (f *floor) place(key string, lines ...map[string]any) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.diner("alpha", key, http.MethodPost, "/api/public/orders", f.orderBody(uuid.New(), f.code, lines...))
}

// phone is a new phone that has sent its first order.
func (f *floor) phone() string {
	f.t.Helper()
	key := newKey()
	expect(f.t, "first order", f.place(key), http.StatusOK, "")
	return key
}

func (f *floor) me(key string) map[string]any {
	f.t.Helper()
	rec := f.diner("alpha", key, http.MethodGet, "/api/public/table-phones/me", nil)
	expect(f.t, "me", rec, http.StatusOK, "")
	return decode(f.t, rec)
}

func (f *floor) state(key string) string { return str(f.t, f.me(key), "state") }

func (f *floor) pin(key string) string {
	f.t.Helper()
	me := f.me(key)
	pin, ok := me["pin"].(string)
	if !ok || !regexp.MustCompile(`^[0-9]{4}$`).MatchString(pin) {
		f.t.Fatalf("no PIN: %v", me)
	}
	return pin
}

// lines lists the states of the phone's dishes, in order.
func (f *floor) lines(key string) string {
	f.t.Helper()
	var out []string
	for _, o := range f.me(key)["orders"].([]any) {
		for _, l := range o.(map[string]any)["lines"].([]any) {
			out = append(out, str(f.t, l.(map[string]any), "state"))
		}
	}
	return strings.Join(out, ",")
}

// lineStates is every line of the restaurant as the database holds it.
func (f *floor) lineStates() string {
	f.t.Helper()
	var s string
	if err := f.d.Admin.QueryRow(context.Background(), `SELECT coalesce(string_agg(l.state || coalesce(':' || l.cancel_reason, ''), ',' ORDER BY o.placed_at, l.position), '')
		FROM order_lines l JOIN orders o ON o.id = l.order_id WHERE l.restaurant_id = $1`, restA).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *floor) tablePath(suffix string) string {
	return appPath(restA, "/tables/"+f.table.String()+suffix)
}

func (f *floor) enter(c *client, pin string) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.send(c, http.MethodPost, f.tablePath("/pin"), map[string]any{"pin": pin})
}

// connect enters the phone's PIN.
func (f *floor) connect(key string) {
	f.t.Helper()
	expect(f.t, "PIN", f.enter(f.waiter, f.pin(key)), http.StatusOK, "")
}

// wrongPIN is a PIN no phone of the keys shows.
func (f *floor) wrongPIN(keys ...string) string {
	var used []string
	for _, k := range keys {
		if p, ok := f.me(k)["pin"].(string); ok {
			used = append(used, p)
		}
	}
	for _, p := range []string{"0000", "1111", "2222", "3333", "4444", "5555"} {
		if !slices.Contains(used, p) {
			return p
		}
	}
	return "6666"
}

// question is the phone the main phone is asked about, or "".
func (f *floor) question(main string) string {
	f.t.Helper()
	q, ok := f.me(main)["question"].(map[string]any)
	if !ok {
		return ""
	}
	return str(f.t, q, "phone_id")
}

func (f *floor) answer(main, phone string, allow bool) *httptest.ResponseRecorder {
	f.t.Helper()
	return f.diner("alpha", main, http.MethodPost, "/api/public/table-phones/"+phone+"/answer", map[string]any{"allow": allow})
}

// phoneID is the ID of the phone's latest record.
func (f *floor) phoneID(key string) string { return str(f.t, f.me(key), "phone_id") }

func problem(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var p struct {
		Detail string         `json:"detail"`
		Errors map[string]any `json:"errors"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p.Errors == nil {
		p.Errors = map[string]any{}
	}
	p.Errors["detail"] = p.Detail
	return p.Errors
}

func TestFirstPinMakesMainPhone(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	if me := f.me(a); me["state"] != "waiting_for_pin" || me["table_label"] != "Table 4" {
		t.Fatalf("%v", me)
	}
	if got := f.lines(a); got != "waiting_for_table" {
		t.Fatal(got)
	}
	rec := f.enter(f.waiter, f.pin(a))
	expect(t, "PIN", rec, http.StatusOK, "")
	if decode(t, rec)["is_main"] != true {
		t.Fatalf("%s", rec.Body)
	}
	me := f.me(a)
	if me["state"] != "connected" || me["is_main"] != true || me["pin"] != nil {
		t.Fatalf("%v", me)
	}
	if got := f.lines(a); got != "in_kitchen" {
		t.Fatal(got)
	}
	if n := f.count(`SELECT count(*) FROM table_visits WHERE table_id = $1 AND state = 'open' AND opened_by = $2`, f.table, f.waiter.user); n != 1 {
		t.Fatal("the PIN did not open the visit")
	}
	if len(f.events("table_visit.opened", restA)) != 1 || len(f.events("table_phone.connected", restA)) != 1 {
		t.Fatal("events")
	}
}

func TestTwoPinsAtOnce(t *testing.T) {
	f := newFloor(t)
	a, b := f.phone(), f.phone()
	other := f.restaurantUser(restA, "manager")
	pins := []string{f.pin(a), f.pin(b)}
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i, c := range []*client{f.waiter, other} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = f.enter(c, pins[i]).Code
		}()
	}
	wg.Wait()
	slices.Sort(codes)
	if codes[0] != http.StatusOK || codes[1] != http.StatusUnprocessableEntity {
		t.Fatalf("answers %v", codes)
	}
	states := []string{f.state(a), f.state(b)}
	slices.Sort(states)
	if states[0] != "asking_main_phone" || states[1] != "connected" {
		t.Fatalf("states %v", states)
	}
	main, joiner := a, b
	if f.state(b) == "connected" {
		main, joiner = b, a
	}
	if f.question(main) != f.phoneID(joiner) {
		t.Fatal("the main phone is not asked about the other one")
	}
}

func TestWrongPinCounts(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	wrong := f.wrongPIN(a)
	for i := 4; i >= 1; i-- {
		rec := f.enter(f.waiter, wrong)
		expect(t, "wrong", rec, http.StatusUnprocessableEntity, "pin_wrong")
		if got := problem(t, rec)["tries_left"]; got != itoa(i) {
			t.Fatalf("tries left %v, want %d", got, i)
		}
	}
	rec := f.enter(f.waiter, wrong)
	expect(t, "the fifth", rec, http.StatusTooManyRequests, "pin_locked")
	if problem(t, rec)["retry_at"] == nil {
		t.Fatalf("%s", rec.Body)
	}
	expect(t, "right PIN while locked", f.enter(f.waiter, f.pin(a)), http.StatusTooManyRequests, "pin_locked")
	expect(t, "a colleague", f.enter(f.restaurantUser(restA, "manager"), f.pin(a)), http.StatusOK, "")
	if len(f.events("table_pin.locked", restA)) != 1 {
		t.Fatal("no table_pin.locked event")
	}

	f.advance(61 * time.Second)
	rec = f.enter(f.waiter, wrong)
	expect(t, "free again", rec, http.StatusUnprocessableEntity, "pin_wrong")
	// A right PIN starts the count again. The next phone gets a PIN once the
	// main phone has not answered.
	b := f.phone()
	f.advance(31 * time.Second)
	f.connect(b)
	rec = f.enter(f.waiter, wrong)
	if got := problem(t, rec)["tries_left"]; got != "4" {
		t.Fatalf("after a right PIN: %v", got)
	}
}

func TestOldPinRefused(t *testing.T) {
	f := newFloor(t)
	refused := func(what, pin string) {
		t.Helper()
		expect(t, what, f.enter(f.waiter, pin), http.StatusUnprocessableEntity, "pin_wrong")
		// A right PIN later: keep the waiter unlocked.
		f.exec(`DELETE FROM table_pin_tries`)
	}
	old := f.phone()
	pin := f.pin(old)
	f.advance(15 * time.Minute)
	refused("after expiry", pin)

	a, b := f.phone(), f.phone()
	pinB := f.pin(b)
	pinA := f.pin(a)
	f.connect(a)
	refused("after the main phone was asked", pinB)
	refused("after use", pinA)

	f.advance(31 * time.Second) // b waits for a PIN again
	pinB = f.pin(b)
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	refused("after closing", pinB)
}

func TestPinOfAnotherTableRefused(t *testing.T) {
	f := newFloor(t)
	_, code5 := f.env.table(restA, "Table 5")
	key := newKey()
	expect(t, "order at table 5", f.diner("alpha", key, http.MethodPost, "/api/public/orders", f.orderBody(uuid.New(), code5)), http.StatusOK, "")
	rec := f.enter(f.waiter, f.pin(key))
	expect(t, "at table 4", rec, http.StatusUnprocessableEntity, "pin_wrong")
	if got := problem(t, rec); got["detail"] != "This PIN is not for Table 4." || got["tries_left"] != "4" {
		t.Fatalf("%v", got)
	}
	if f.count(`SELECT count(*) FROM table_visits`) != 0 || f.state(key) != "waiting_for_pin" {
		t.Fatal("a wrong table's PIN opened something")
	}
}

func TestForeignTablePin404(t *testing.T) {
	f := newFloor(t)
	other := f.restaurantUser(restB, "owner")
	expect(t, "another restaurant's path", f.enter(other, "1234"), http.StatusNotFound, "not_found")
	expect(t, "its own path, alpha's table", f.send(other, http.MethodPost, appPath(restB, "/tables/"+f.table.String()+"/pin"),
		map[string]any{"pin": "1234"}), http.StatusNotFound, "not_found")
}

func TestPinSurvivesReload(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	pin := f.pin(a)
	f.advance(10 * time.Minute)
	if again := f.pin(a); again != pin {
		t.Fatalf("the PIN changed: %s then %s", pin, again)
	}
}

func TestFifthPhoneTurnedAway(t *testing.T) {
	f := newFloor(t)
	var pins []string
	for range 4 {
		pins = append(pins, f.pin(f.phone()))
	}
	slices.Sort(pins)
	if len(slices.Compact(pins)) != 4 {
		t.Fatalf("two phones of a table share a PIN: %v", pins)
	}
	fifth := f.phone()
	me := f.me(fifth)
	if me["state"] != "turned_away" || me["pin"] != nil {
		t.Fatalf("%v", me)
	}
	if !strings.HasSuffix(f.lineStates(), ",cancelled:turned_away") {
		t.Fatal(f.lineStates())
	}
}

func TestTurnedAwayCancelsOrder(t *testing.T) {
	t.Run("silence with four waiting", func(t *testing.T) {
		f := newFloor(t)
		main := f.phone()
		f.connect(main)
		for range 5 {
			f.phone()
		}
		// Each of the five is asked in turn; four then wait for a PIN.
		f.advance(5*30*time.Second + time.Second)
		f.me(main)
		if n := f.count(`SELECT count(*) FROM visit_devices WHERE state = 'waiting_for_pin'`); n != 4 {
			t.Fatalf("%d wait for a PIN", n)
		}
		if n := f.count(`SELECT count(*) FROM visit_devices WHERE state = 'turned_away'`); n != 1 {
			t.Fatalf("%d turned away", n)
		}
		if n := f.count(`SELECT count(*) FROM order_lines WHERE state = 'cancelled' AND cancel_reason = 'turned_away' AND cancelled_by_kind = 'system'`); n != 1 {
			t.Fatalf("%d lines cancelled", n)
		}
	})
	t.Run("the main phone is gone", func(t *testing.T) {
		f := newFloor(t)
		main := f.phone()
		f.connect(main)
		for range 5 {
			f.phone()
		}
		expect(t, "remove", f.send(f.waiter, http.MethodPost, appPath(restA, "/table-phones/"+f.phoneID(main)+"/remove"), nil), http.StatusNoContent, "")
		if n := f.count(`SELECT count(*) FROM visit_devices WHERE state = 'waiting_for_pin'`); n != 4 {
			t.Fatalf("%d wait for a PIN", n)
		}
		if n := f.count(`SELECT count(*) FROM visit_devices WHERE state = 'turned_away'`); n != 1 {
			t.Fatalf("%d turned away", n)
		}
	})
	t.Run("clear", func(t *testing.T) {
		f := newFloor(t)
		a := f.phone()
		expect(t, "clear", f.send(f.waiter, http.MethodPost, f.tablePath("/clear-waiting"), nil), http.StatusNoContent, "")
		if f.state(a) != "turned_away" || f.lineStates() != "cancelled:turned_away" {
			t.Fatal(f.state(a), f.lineStates())
		}
		if len(f.events("table_phone.waiting_cleared", restA)) != 1 {
			t.Fatal("no event")
		}
	})
}

func TestPinNeverInStaffAnswerLogOrEvent(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	pin := f.pin(a)
	wrong := f.enter(f.waiter, f.wrongPIN(a))
	right := f.enter(f.waiter, pin)
	expect(t, "PIN", right, http.StatusOK, "")

	holds := func(raw []byte) bool {
		var v any
		if err := json.Unmarshal(raw, &v); err != nil {
			return false
		}
		var walk func(any) bool
		walk = func(x any) bool {
			switch x := x.(type) {
			case string:
				return x == pin
			case float64:
				return x == atof(pin)
			case []any:
				return slices.ContainsFunc(x, walk)
			case map[string]any:
				for k, y := range x {
					if strings.Contains(strings.ToLower(k), "pin") && k != "pin_locked" || walk(y) {
						return true
					}
				}
			}
			return false
		}
		return walk(v)
	}
	for name, raw := range map[string][]byte{"wrong": wrong.Body.Bytes(), "right": right.Body.Bytes()} {
		if holds(raw) {
			t.Errorf("the staff answer %s holds it: %s", name, raw)
		}
	}
	for _, line := range strings.Split(f.logs.String(), "\n") {
		if line != "" && holds([]byte(line)) {
			t.Errorf("a log line holds it: %s", line)
		}
	}
	rows, err := f.d.Admin.Query(context.Background(), `SELECT payload FROM audit_logs`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var p []byte
		if err := rows.Scan(&p); err != nil {
			t.Fatal(err)
		}
		if holds(p) {
			t.Errorf("an event holds it: %s", p)
		}
	}
}

func atof(s string) float64 {
	n := 0.0
	for _, c := range s {
		n = n*10 + float64(c-'0')
	}
	return n
}

// joined is a floor with a connected main phone.
func joined(t *testing.T) (*floor, string) {
	t.Helper()
	f := newFloor(t)
	a := f.phone()
	f.connect(a)
	return f, a
}

func TestYesNoAndSilence(t *testing.T) {
	f, main := joined(t)
	b := f.phone()
	if f.state(b) != "asking_main_phone" || f.me(b)["pin"] != nil {
		t.Fatalf("%v", f.me(b))
	}
	expect(t, "yes", f.answer(main, f.question(main), true), http.StatusNoContent, "")
	// Staff first: its waiting order now waits for staff.
	if f.state(b) != "connected" || f.lines(b) != "waiting_for_staff" || f.me(b)["is_main"] != false {
		t.Fatalf("%v", f.me(b))
	}
	c := f.phone()
	expect(t, "no", f.answer(main, f.question(main), false), http.StatusNoContent, "")
	if f.state(c) != "refused" || f.lineStates() != "in_kitchen,waiting_for_staff,cancelled:refused" {
		t.Fatal(f.state(c), f.lineStates())
	}
	d := f.phone()
	f.advance(30 * time.Second)
	if f.state(d) != "waiting_for_pin" {
		t.Fatalf("%v", f.me(d))
	}
	f.pin(d)

	// With the kitchen route a Yes sends the order straight on.
	f.route("kitchen")
	g := f.phone()
	expect(t, "yes", f.answer(main, f.phoneID(g), true), http.StatusNoContent, "")
	if f.lines(g) != "in_kitchen" {
		t.Fatal(f.lines(g))
	}
}

func TestLateYes(t *testing.T) {
	f, main := joined(t)
	b := f.phone()
	id := f.question(main)
	f.advance(31 * time.Second)
	f.pin(b)
	// The main phone is still offered the question, so that a late Yes can be tapped.
	if f.question(main) != id {
		t.Fatalf("no question left: %v", f.me(main))
	}
	expect(t, "late yes", f.answer(main, id, true), http.StatusNoContent, "")
	if f.state(b) != "connected" {
		t.Fatalf("%v", f.me(b))
	}
}

func TestRefusedPhoneAsksAgain(t *testing.T) {
	f, main := joined(t)
	b := f.phone()
	expect(t, "no", f.answer(main, f.question(main), false), http.StatusNoContent, "")
	expect(t, "at once", f.place(b), http.StatusTooManyRequests, "ask_later")
	f.advance(61 * time.Second)
	expect(t, "after a minute", f.place(b), http.StatusOK, "")
	if f.state(b) != "asking_main_phone" || f.question(main) != f.phoneID(b) {
		t.Fatalf("%v", f.me(b))
	}
}

func TestOneQuestionAtATime(t *testing.T) {
	f, main := joined(t)
	b := f.phone()
	c := f.phone()
	if f.question(main) != f.phoneID(b) {
		t.Fatal("the first to ask comes first")
	}
	expect(t, "the queued one", f.answer(main, f.phoneID(c), true), http.StatusNotFound, "not_found")
	expect(t, "yes", f.answer(main, f.phoneID(b), true), http.StatusNoContent, "")
	if f.question(main) != f.phoneID(c) {
		t.Fatal("the next one is not asked")
	}
	// Only the main phone answers.
	expect(t, "a joined phone", f.answer(b, f.phoneID(c), true), http.StatusNotFound, "not_found")
}

// joinedTwo is a floor with a main phone and a second connected one.
func joinedTwo(t *testing.T) (*floor, string, string) {
	t.Helper()
	f, a := joined(t)
	b := f.phone()
	expect(t, "yes", f.answer(a, f.question(a), true), http.StatusNoContent, "")
	return f, a, b
}

func TestHandOver(t *testing.T) {
	f, a, b := joinedTwo(t)
	others := f.me(a)["other_phones"].([]any)
	if len(others) != 1 || str(t, others[0].(map[string]any), "phone_id") != f.phoneID(b) {
		t.Fatalf("%v", others)
	}
	expect(t, "hand over", f.diner("alpha", a, http.MethodPost, "/api/public/table-phones/"+f.phoneID(b)+"/make-main", nil), http.StatusNoContent, "")
	if f.me(a)["is_main"] != false || f.me(b)["is_main"] != true {
		t.Fatal("not handed over")
	}
	expect(t, "no longer main", f.diner("alpha", a, http.MethodPost, "/api/public/table-phones/"+f.phoneID(a)+"/make-main", nil),
		http.StatusNotFound, "not_found")
	expect(t, "staff choose", f.send(f.waiter, http.MethodPost, appPath(restA, "/table-phones/"+f.phoneID(a)+"/make-main"), nil), http.StatusNoContent, "")
	if f.me(a)["is_main"] != true {
		t.Fatal("staff could not choose")
	}
	expect(t, "another restaurant", f.send(f.restaurantUser(restB, "owner"), http.MethodPost,
		appPath(restB, "/table-phones/"+f.phoneID(a)+"/make-main"), nil), http.StatusNotFound, "not_found")
}

func TestRemovedMainPhoneFollowedByNext(t *testing.T) {
	f, a, b := joinedTwo(t)
	c := f.phone()
	expect(t, "yes", f.answer(a, f.question(a), true), http.StatusNoContent, "")
	expect(t, "remove", f.send(f.waiter, http.MethodPost, appPath(restA, "/table-phones/"+f.phoneID(a)+"/remove"), nil), http.StatusNoContent, "")
	if f.state(a) != "removed" || f.me(b)["is_main"] != true || f.me(c)["is_main"] != false {
		t.Fatalf("%v %v %v", f.me(a), f.me(b), f.me(c))
	}
	if len(f.events("table_phone.removed", restA)) != 1 || len(f.events("table_phone.main_changed", restA)) != 1 {
		t.Fatal("events")
	}
}

func TestRemoveAllNeedsPinAgain(t *testing.T) {
	f, a, b := joinedTwo(t)
	c := f.phone()
	expect(t, "remove all", f.send(f.waiter, http.MethodPost, f.tablePath("/remove-phones"), nil), http.StatusNoContent, "")
	if f.state(a) != "removed" || f.state(b) != "removed" {
		t.Fatal("still connected")
	}
	// The one that was asking now needs a PIN, and so does a new one.
	f.pin(c)
	d := f.phone()
	f.pin(d)
}

func TestRemovedPhoneKeepsDishes(t *testing.T) {
	f, a, b := joinedTwo(t)
	expect(t, "remove", f.send(f.waiter, http.MethodPost, appPath(restA, "/table-phones/"+f.phoneID(b)+"/remove"), nil), http.StatusNoContent, "")
	if got := f.lineStates(); got != "in_kitchen,waiting_for_staff" {
		t.Fatal(got)
	}
	_ = a
}

func TestCallStaffAfterFiveMinutes(t *testing.T) {
	f := newFloor(t)
	a := f.phone()
	call := func() *httptest.ResponseRecorder {
		return f.diner("alpha", a, http.MethodPost, "/api/public/table-phones/me/call-staff", nil)
	}
	f.advance(5*time.Minute - 10*time.Second)
	expect(t, "too early", call(), http.StatusConflict, "too_early")
	f.advance(10 * time.Second)
	expect(t, "call", call(), http.StatusNoContent, "")
	if me := f.me(a); me["staff_called"] != true || me["staff_on_the_way"] != false {
		t.Fatalf("%v", me)
	}
	expect(t, "on my way", f.send(f.waiter, http.MethodPost, f.tablePath("/on-my-way"), nil), http.StatusNoContent, "")
	if me := f.me(a); me["staff_on_the_way"] != true {
		t.Fatalf("%v", me)
	}
}

func TestCloseDisconnectsAll(t *testing.T) {
	f, a, b := joinedTwo(t)
	c := f.phone() // still asking
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	if f.state(a) != "ended" || f.state(b) != "ended" || f.state(c) != "turned_away" {
		t.Fatal(f.state(a), f.state(b), f.state(c))
	}
	if f.count(`SELECT count(*) FROM table_visits WHERE state = 'closed' AND main_phone_id IS NULL`) != 1 {
		t.Fatal("the visit is not closed")
	}
	if len(f.events("table_visit.closed", restA)) != 1 {
		t.Fatal("no event")
	}
	expect(t, "closed already", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNotFound, "not_found")
}

func TestCloseWithDishesOnlyAtTestRestaurants(t *testing.T) {
	f, _ := joined(t)
	f.exec(`UPDATE restaurants SET kind = 'pilot' WHERE id = $1`, restA)
	expect(t, "dishes to pay", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusConflict, "table_not_empty")
	f.exec(`UPDATE order_lines SET state = 'cancelled', cancel_reason = 'sold_out', cancelled_by_kind = 'system'`)
	expect(t, "nothing to pay", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
}

func TestNextVisitSeesNothing(t *testing.T) {
	f, a := joined(t)
	expect(t, "close", f.send(f.waiter, http.MethodPost, f.tablePath("/close"), nil), http.StatusNoContent, "")
	b := f.phone()
	f.connect(b)
	me := f.me(b)
	if len(me["orders"].([]any)) != 1 || me["is_main"] != true || len(me["other_phones"].([]any)) != 0 {
		t.Fatalf("%v", me)
	}
	if old := f.me(a); old["state"] != "ended" || len(old["orders"].([]any)) != 0 {
		t.Fatalf("%v", old)
	}
}

func TestPhotoOfQRNeverReachesKitchen(t *testing.T) {
	for _, route := range []string{"staff_first", "kitchen"} {
		t.Run(route, func(t *testing.T) {
			f := newFloor(t)
			f.route(route)
			a := f.phone()
			f.advance(15 * time.Minute)
			if f.state(a) != "expired" || f.lineStates() != "cancelled:no_pin" {
				t.Fatal(f.state(a), f.lineStates())
			}
			// The same phone with a main phone at the table: no Yes, no PIN.
			main := f.phone()
			f.connect(main)
			expect(t, "again", f.place(a), http.StatusOK, "")
			f.advance(20 * time.Minute)
			f.me(main)
			if got := f.lineStates(); got != "cancelled:no_pin,in_kitchen,cancelled:no_pin" {
				t.Fatal(got)
			}
		})
	}
}

func TestStaffPermissionsAtTables(t *testing.T) {
	f := newFloor(t)
	f.staffSwitch(f.owner, restA, false)
	for _, path := range []string{"/pin", "/clear-waiting", "/on-my-way", "/close", "/remove-phones"} {
		expect(t, "switched off "+path, f.send(f.waiter, http.MethodPost, f.tablePath(path), map[string]any{"pin": "1234"}),
			http.StatusForbidden, "forbidden_capability")
	}
	for _, path := range []string{"/make-main", "/remove"} {
		expect(t, "switched off "+path, f.send(f.waiter, http.MethodPost, appPath(restA, "/table-phones/"+uuid.NewString()+path), nil),
			http.StatusForbidden, "forbidden_capability")
	}
}

// The queue for the main phone is as short as the queue for a PIN (D-182).
func TestQuestionQueueIsBounded(t *testing.T) {
	t.Run("a fifth is turned away", func(t *testing.T) {
		f, _ := joined(t)
		for range 4 {
			if k := f.phone(); f.state(k) != "asking_main_phone" {
				t.Fatalf("%v", f.me(k))
			}
		}
		if k := f.phone(); f.state(k) != "turned_away" {
			t.Fatalf("%v", f.me(k))
		}
	})
	t.Run("unanswered while four wait for a PIN", func(t *testing.T) {
		f, main := joined(t)
		for range 4 {
			f.phone()
		}
		f.advance(4*30*time.Second + time.Second)
		f.me(main)
		late := f.phone()
		if f.state(late) != "asking_main_phone" {
			t.Fatalf("%v", f.me(late))
		}
		f.advance(31 * time.Second)
		if f.state(late) != "turned_away" {
			t.Fatalf("%v", f.me(late))
		}
	})
}
