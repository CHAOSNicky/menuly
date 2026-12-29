# Kitchen screen: implementation plan

## Now

- **Phase:** Review and close. The founder asked for all of it to be finished (2026-12-29).
- **Next action:** review the whole branch. All seven build tasks are done.
- **Migration:** 00058 (doc 06 §1.1). `main` has 00045; Branding and menu designs brings 00046 to 00048.
- **Checks:** `make check`, `make migrate`, `make rlscheck` and the journeys `kitchen`, `live-orders`, `table-pin`, `tables`, `languages-layout` (Chromium, 1280 and 360 px) passed.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (this is not a subagent-driven task, CLAUDE.md). The build runs on Sonnet 5.6 at the effort of each task's **Model** line; the founder sets `/effort` first (doc 13 §6.6). Steps use checkbox (`- [ ]`) syntax. Each task ends with its quick checks, a commit with this file updated, and a push.

**Goal:** the kitchen sees each order on a screen in its own language, with the dishes to pack clearly marked, and marks each dish as being made and ready.

**Architecture:** the kitchen screen is a page of the restaurant dashboard with its own answer from the server, `GET /kitchen/live`, built on the change counter that Tables and ordering made (`order_feed`). Marking runs through `ordering.atOrder`, so it takes the same locks as confirming and cancelling. The code stays in `internal/ordering` and `packages/ordering`.

**Tech stack:** as today; no new dependency.

**Spec:** doc 06 §1 (row Kitchen screen) and §1.1; doc 02 E16, FR-15.8, FR-15.13; doc 04 §5.12, §6, §7 invariants 27, 33; doc 05 §3.13; D-122, D-126, D-128, D-147, D-170, D-176, D-187, D-188 (b), D-196.

## Global Constraints

- The repository is public: placeholders only in tests (`Masala Dosa`, `Table 4`, `Asha`).
- **Migration 00058**, expand-only (D-75): the release on `main` keeps working on the migrated database.
- **Lock order** as in Tables and ordering: table, visit, phones, `orders`, `order_lines`, `order_feed` last. Every change of an order goes through `atOrder` and stamps the order with `ch.order`.
- **The kitchen answer never holds** a dish that is `waiting_for_table`, `waiting_for_staff` or `confirmed`, a price, a phone, a PIN or a phone number (D-170).
- **Never in a log or an event:** a cooking request's free text, a customer's name.
- **Another restaurant's order is 404.** The Menuly team's dashboard has no kitchen route, only the language setting.
- Every endpoint: a route rule, `openapi.yaml` (tag `kitchen`; the language setting is tag `tables`), `openapitest.Check`, an isolation test and a permission test for each role that must be refused. Every event has a closed schema and a line in doc 09.
- Every new text exists in English, Kannada, Hindi and Tamil (D-139). Every view has loading, empty and error states; the first axe run at 360 px, 800 px (a cheap tablet) and desktop belongs to the screen's task.
- **Branding and menu designs merges first.** It changes the dashboards' frame and the look of the live orders and tables pages, and holds D-190 to D-195; new decisions of this task start at D-196. Take in `main` as soon as it is merged, and before Task 4 at the latest: Tasks 4 to 6 change the same pages and follow its frame and styles. If it is not merged when Task 3 is done, stop and tell the founder.
- No change to `release.yml`, `deploy.yml` or `infra/`. No AWS command, no deploy.

## Review Focus

1. **The cook taps Start while a waiter marks one portion to pack, or cancels:** the tap is refused, the screen shows the new state, and nothing is started unseen. Test: Task 3 `TestStartRefusesWhatTheCookDidNotSee`, `TestStartRacesCancel`.
2. **The tablet loses its connection for ten minutes:** a line says so and stays; then every missed order shows, with one sound. Test: Task 5 `catches up after a lost connection`.
3. **The cook taps twice, or two tablets mark the same dish:** one result and no error. Test: Task 3 `TestMarkTwiceIsQuiet`.
4. **A table is closed right after its last dish was cancelled:** the kitchen still sees the cancelled dish until Seen. Test: Task 2 `TestCancelledDishOutlivesTheTable`.
5. **A dish has no name in the kitchen's language, or a very long note:** the English name shows, and the note wraps in full. Test: Task 5 `falls back to English`, `shows a 200-character note in full`.

---

## Design notes

### Decided by the founder (2026-12-29, D-196)

| Point | Answer |
| --- | --- |
| Where | Its own page in the restaurant dashboard, large text and buttons, for whoever may take orders |
| Order of the cards | Oldest first, with a sound for each new order |
| Marking | Each dish: new, being made, ready, one tap each. "Start all" and "All ready" do the whole order |
| A wrong tap | Can be undone at any time, with name and time saved. After an undo of Start, Staff may cancel again under the default setting |
| A cancelled dish | Stays, crossed out, until the kitchen taps Seen |
| A dish changed to takeaway | Marked as changed |
| Finished orders | Fold away; they leave once served, or after 30 minutes |
| The kitchen's language | Picked by an Owner, a Manager or the Menuly team, next to the table settings |
| Live orders page | Each dish's progress, and one sound when an order is fully ready |
| Warning | Staff see it when the kitchen screen was used that day and stops answering while orders wait |
| Screen or printed tickets | The choice comes with Kitchen printing |

### Approaches considered

- *Updates:* (a) the existing change counter, asked every 3 seconds; (b) an open connection. (a): a lost connection needs no special case.
- *The answer:* (a) reuse `GET /orders/live`; (b) an answer of its own. (b): the kitchen gets no prices, phones or waiting orders, and the server decides what shows (D-170).
- *The place:* (a) a page of the dashboard; (b) an app or login of its own. (a): D-128 and doc 04 §6 use a Staff account, and (b) adds work and brings nothing now.

### Calls made in this plan, approved by the founder (2026-12-29)

1. **The time on a card** counts from the moment the order reached the kitchen, not from when the guest sent it. A first order may have waited for its PIN.
2. **A tap is checked against what the cook saw:** the dish's state, quantity and takeaway mark. If one changed, the whole tap is refused and the screen shows what is current.
3. **One step at a time,** forward and back. "All ready" shows only when no dish of the order is new.
4. **The kitchen also sounds** when a dish is cancelled, since the cook may be making it.
5. **"Used that day"** means that a kitchen screen asked on the same India-time date, or in the last 2 hours (service past midnight). The warning shows after 1 minute of silence, while an order that is not served, at an open table or without one, has a dish that reached the kitchen in the last 2 hours and is not ready. A tablet switched off in the evening causes no warning the next morning; a tablet nobody switched on that day causes none either.
6. **The page hides the dashboard's frame,** so the tablet's whole width shows orders. A link leads back.
7. **The page speaks the kitchen's language,** whatever the login's own language is. The rest of the dashboard keeps the login's language.
8. **Served or closed wins:** the order leaves the screen even with dishes not marked ready, since marking is no duty. Undoing Served brings it back. Only an unseen cancelled dish stays, also of a served order, for one day at most.

Known limits: marking and Served are both optional, so an order can leave the screen before its dishes are marked; the page must stay open, with the sound switched on by one tap; the login ends after 30 days, or 7 days without use, and the page then says so.

### Data (migration 00058)

- `ordering_settings.kitchen_locale text NOT NULL DEFAULT 'en' CHECK (kitchen_locale IN ('en','kn','hi','ta'))`. `kitchen_output` comes with Kitchen printing.
- `orders.kitchen_at timestamptz`: when its first dish went to the kitchen. Readers use `coalesce(kitchen_at, confirmed_at, placed_at)`, so orders of the earlier release work. `GRANT UPDATE (kitchen_at) ON orders TO app_diner`, because a main phone's Yes can send an order to the kitchen.
- `order_lines.ready_at timestamptz`, `order_lines.pack_changed boolean NOT NULL DEFAULT false`, `order_lines.cancel_unseen boolean NOT NULL DEFAULT false`, with `CHECK (NOT cancel_unseen OR state = 'cancelled')`.
- `kitchen_screens (restaurant_id uuid PRIMARY KEY REFERENCES restaurants(id), seen_at timestamptz NOT NULL)`: when a kitchen screen last asked, written at most every 15 seconds. Row-level security as everywhere; `SELECT, INSERT, UPDATE` for `app_tenant`, `SELECT` for `app_platform` and `app_readonly`, nothing for `app_diner`. It is not part of the change counter.

### What the kitchen screen shows

An order is on the screen when
- it is not served, and its visit is open, or it has no table and was placed in the last 24 hours; and it has a dish `in_kitchen` or `being_made`, or a dish whose `ready_at` is less than 30 minutes ago; **or**
- it was placed in the last 24 hours and has a dish with `cancel_unseen`, also when it is served or its table is closed; then only these dishes show.

Otherwise it shows the dishes `in_kitchen`, `being_made` and `ready`, and the cancelled ones with `cancel_unseen`. With `since`, an order that changed and is not on the screen comes as `{"id": …, "closed": true}` and nothing else.

### Routes

Restaurant dashboard, below `/api/restaurants/{rid}`:

| Method and path | Capability |
| --- | --- |
| `GET /kitchen/live?since=` | `orders.handle` |
| `POST /kitchen/orders/{oid}/mark` (`from`, `to`, `dishes[]` of `id`, `quantity`, `takeaway`; 1 to 200, since an order of 50 lines grows when portions are split) → 204; 409 `version_conflict`, `already_cancelled`, `order_served`, `table_closed`, `not_in_kitchen`; 422 for a step that is not one of the four | `orders.handle` |
| `POST /kitchen/orders/{oid}/seen` (`dishes[]` of IDs) → 204 | `orders.handle` |
| `PUT /ordering-settings/kitchen-locale` (`kitchen_locale`, `from`; 409 `version_conflict`); also below `/api/admin/restaurants/{rid}` | `tables.manage`; team: `restaurants.tables.manage`, with the restaurant's request after onboarding (D-144) |

`GET /ordering-settings` adds `kitchen_locale`. `GET /orders/live` adds `kitchen_silent_since` (a time, or absent), also when nothing else changed.

### Events (doc 09)

- `order.kitchen_marked` (A): `from`, `to` (`in_kitchen`, `being_made`, `ready`), `line_ids`. One per tap; the audit row holds who and when.
- `kitchen_locale.changed` (A): `from`, `to`.

### Screens

| Screen | Where | Needs |
| --- | --- | --- |
| Kitchen | `/r/:rid/kitchen`, in the navigation after Live orders | `GET /kitchen/live` |
| Table settings | `/r/:rid/tables` and the admin restaurant page | a language choice of its own with a Save button |
| Live orders | existing | the ready sound, a "Ready" badge on a fully ready order, the warning line |

```
< Back    KITCHEN                                   [Turn sound on]
Table 4 · 3 min                        Counter · Asha · 1 min
2 × Masala Dosa   Less spicy  [Start]  1 × Idli  PACK (changed)  [Start]
1 × Filter Coffee BEING MADE  [Ready]  "no coconut please"
                              [Undo]   1 × Vada  CANCELLED       [Seen]
[Start all]                            [Start all]
> Ready (2)
```

Journeys rerun: `live-orders`, `table-pin`, `tables`, `languages-layout`.

## File structure

| File | What |
| --- | --- |
| `services/api/migrations/00058_kitchen.sql` | the data above |
| `services/api/internal/ordering/kitchen.go` | the kitchen answer, marking, Seen, the silent screen |
| `services/api/internal/ordering/kitchen_handlers.go` | the three kitchen routes |
| `services/api/internal/ordering/kitchen_test.go` | their tests |
| `packages/ordering/src/useFeed.ts` | the asking loop, taken out of `useLive.ts` and shared |
| `packages/ordering/src/{Kitchen,KitchenCard}.tsx`, `kitchenApi.ts`, `kitchen.css`, `kitchen.test.tsx` | the screen |
| `packages/ordering/src/KitchenLanguage.tsx` | the language setting |
| `packages/i18n/src/{en,kn,hi,ta}/kitchen.ts` | the texts |
| `packages/i18n/src/index.tsx` | `LocaleScope` |
| `packages/dashboard-shell/src/{routes.ts,ShellLayout.tsx}` | a page without the frame |
| `e2e/journeys/kitchen.spec.ts` | the journey |

## Tasks

### Task 1: The migration and the kitchen's language

**Model:** Sonnet 5.6, `high`.
**Files:** create migration 00058; modify `ordering/{settings,staff_handlers,orders,phones,lines}.go`, `queries.sql`, `httpserver/server.go`, `openapi.yaml`, `audit/events.go` and its registry test, `catalog/gate_test.go`, doc 09.
**Interfaces — Produces:** `Settings.KitchenLocale string` (default `en`); `(*Service) SetKitchenLocale(ctx context.Context, scope db.Scope, a teamchange.Actor, from, to string) (SettingsView, error)`; query `SetKitchenAt(restaurant_id, order_ids uuid[], kitchen_at)`, which writes only where `kitchen_at IS NULL`.

- [x] Tests, failing, in `settings_test.go`: `TestKitchenLocale` (default `en`; Owner and Manager save `kn`, one `kitchen_locale.changed` event with `from` and `to`; the same value again records nothing; `fr` is 422 `kitchen_locale_invalid`; a stale `from` is 409 `version_conflict`; saving ordering or the cancel setting afterwards keeps `kn`), `TestKitchenLocaleRefused` (Staff 403, also with Counter access; another restaurant 404; on the admin route Support and Photographer are refused), and the row `kitchen-locale` in `catalog/gate_test.go` (the team needs the recorded request after onboarding, and the Owner is told with the field `kitchen_locale`).
- [x] Test, failing, in `kitchen_test.go`: `TestKitchenAt`, a table test: by hand, by PIN, by Yes on the `kitchen` route, by Confirm on `staff_first`, and a connected phone's later order on the `kitchen` route each set `kitchen_at` to that moment; an order that still waits has none; marking or splitting a dish later does not move it.
- [x] Migration, settings, `SetKitchenAt` in the order insert, `connect` and `Confirm`, route on both dashboards, contract, event.
- [x] `make migrate`, `make rlscheck`, `go test ./internal/ordering/... ./internal/catalog/... ./internal/audit/...` through `make go-test`, `make go-lint`: pass. Commit, push.

### Task 2: What the kitchen sees

**Model:** Sonnet 5.6, `high`.
**Files:** create `ordering/{kitchen,kitchen_handlers,kitchen_test}.go`; modify `queries.sql`, `live.go`, `httpserver/server.go`, `openapi.yaml`.
**Interfaces — Consumes:** `Settings.KitchenLocale`, `orders.kitchen_at`. **Produces:**

```go
type KitchenView struct {
	ChangeNo int64          `json:"change_no"`
	Now      time.Time      `json:"now"`
	Locale   string         `json:"locale"` // in every answer, so a new language reaches an open screen
	Orders   []KitchenOrder `json:"orders"`
}
type KitchenOrder struct {
	ID           uuid.UUID     `json:"id"`
	Closed       bool          `json:"closed"`
	Source       string        `json:"source,omitempty"`
	TableLabel   string        `json:"table_label,omitempty"`
	CustomerName string        `json:"customer_name,omitempty"`
	KitchenAt    *time.Time    `json:"kitchen_at,omitempty"`
	Lines        []KitchenLine `json:"lines,omitempty"`
}
type KitchenLine struct {
	ID          uuid.UUID           `json:"id"`
	Names       map[string]LineName `json:"names"`
	Quantity    int32               `json:"quantity"`
	Takeaway    bool                `json:"takeaway"`
	PackChanged bool                `json:"pack_changed"`
	State       string              `json:"state"` // in_kitchen, being_made, ready, cancelled
	Requests    []Choice            `json:"requests"`
	Note        string              `json:"note,omitempty"`
}
func (s *Service) Kitchen(ctx context.Context, scope db.Scope, since int64) (KitchenView, error)
```

`LiveView` gets `KitchenSilentSince *time.Time` (`kitchen_silent_since,omitempty`), set to `seen_at` by the rule of call 5 and read before the early return for "nothing changed". Constants: `readyShown = 30 * time.Minute`, `seenEvery = 15 * time.Second`, `silentAfter = time.Minute`, `screenUsed = 2 * time.Hour` (or the same India-time date), `silentOrders = 2 * time.Hour`.

`Kitchen` uses two transactions: first a short `InRestaurantTx` that writes `kitchen_screens` when `seen_at` is older than `seenEvery`; then one `InRestaurantSnapshotTx`, which is read only, for the change number, the locale, the orders and their dishes. The locale is set before the early return for "nothing changed".

- [x] Tests, failing: `TestWaitingOrderNeverInTheKitchen` (both routes: a phone waiting for its PIN, one asking the main phone, an order waiting for staff; with `since = 0` and with a number, the body holds neither the dish's name nor the table's label), `TestKitchenShows` (table, counter and phone-call order with label or name, price entry, quantity, requests in four languages, note as written; no `unit_paise` key), `TestKitchenOldestFirst` (by `kitchen_at`), `TestKitchenDropsServedAndClosed` (served: `closed`; Served undone: back; visit closed: `closed`), `TestReadyLeavesAfter30Minutes` (29 minutes: there; 31: gone with `since = 0`), `TestCancelledDishOutlivesTheTable` (`cancel_unseen` set by SQL; table closed: still there; order served: still there, alone; after 24 hours: gone), `TestKitchenCatchesUp` (each change is seen once from any earlier number; a number above the counter sends everything), `TestKitchenLocaleInEveryAnswer`, `TestKitchenRefused` (Staff with the orders switch off 403, with Counter access 200; another restaurant and the team's roles 404), `TestKitchenSilent` (never used: absent; silent 59 s: absent; 61 s with a dish not ready: set; all ready, served, or table closed: absent; dish older than 2 hours: absent; last seen 23:00 and an order at 10:00 the next day: absent; last seen 23:50 and asked at 00:10: set; also set when `since` equals the counter), `TestKitchenSeenWrittenAtMostEvery15s`.
- [x] Queries, service, handler, route, contract.
- [x] Time `GET /kitchen/live` with 80 orders of 3 dishes and write it under Evidence; it should stay below 20 ms.
- [x] Package tests, `make rlscheck`, `make go-lint`: pass. Commit, push.

### Task 3: Marking dishes

**Model:** Sonnet 5.6, `high`.
**Files:** modify `ordering/{kitchen,kitchen_handlers,lines}.go`, `queries.sql`, `httpserver/server.go`, `openapi.yaml`, `audit/events.go` and its registry test, doc 09; remove `MarkBeingMade`, `LineForKitchen`, `SetBeingMade`, `mark-being-made` in `cmd/menuly/admin.go` and `cmd/menuly/mark_test.go`.
**Interfaces — Produces:**

```go
type SeenDish struct {
	ID       uuid.UUID
	Quantity int
	Takeaway bool
}
func (s *Service) MarkDishes(ctx context.Context, scope db.Scope, orderID uuid.UUID, from, to string, dishes []SeenDish) error
func (s *Service) SeenCancelled(ctx context.Context, scope db.Scope, orderID uuid.UUID, lineIDs []uuid.UUID) error
```

`MarkDishes`, under `atOrder`: the step must be `in_kitchen → being_made`, `being_made → ready` or one of these backwards. A dish already in `to` is skipped. A cancelled dish, a dish not in the kitchen, or one whose state, quantity or takeaway mark differs refuses the whole call. When nothing is left to change, nothing is written. To `ready` sets `ready_at`; any other step clears it. To `being_made` clears `pack_changed`. A served order is 409 `order_served`, a closed table 409 `table_closed`. `SeenCancelled` clears `cancel_unseen`, also at a closed table and on a served order, and is quiet when it is already clear.
`SetTakeaway` sets `pack_changed` on both parts when the line is `in_kitchen`, never on a line that still waits. `CancelLine` sets `cancel_unseen` when the line was `in_kitchen`, `being_made` or `ready`.

- [x] Tests, failing: `TestMarkSteps` (table test of all nine `from`/`to` pairs: four give 204, five 422), `TestBeingMadeEndsTheRightToCancel` (setting `until_cooking`: Staff 403 `cancel_not_allowed` after Start by a direct call; Manager and Counter access 204; after the undo Staff 204; `can_cancel` in the live answer agrees), `TestStartRefusesWhatTheCookDidNotSee` (a portion marked to pack meanwhile: 409 `version_conflict`, no dish of the call changed), `TestStartRacesCancel` (20 rounds at once: either started, or cancelled and the start refused; never a cancelled dish being made; no deadlock), `TestMarkTwiceIsQuiet` (204, one event, the change number stays), `TestMarkWaitingDishRefused` (409 `not_in_kitchen` for each waiting state), `TestMarkServedOrClosed` (both 409; Seen still works on both), `TestStartAllOfASplitFullOrder` (50 lines, one split: 51 dishes in one call), `TestTakeawayAfterOrderingShows` (two of three portions: two lines, both `pack_changed`; on a waiting order: none; after Start: cleared; a dish being made: 409 `being_made`), `TestCancelledUntilSeen` (each of the three kitchen states; a dish cancelled while it waited never shows), `TestMarkEventNamesWho` (user, `from`, `to`, line IDs; no name, no note), `TestMarkAnotherRestaurant404` (mark and seen; a line of another order of the same restaurant too), and Staff with the switch off 403.
- [x] Service, handlers, routes, contract, event; move the tests that set `being_made` by SQL to `MarkDishes` where they mean the kitchen; remove the stand-in command.
- [x] `make go-test`, `make go-lint`: pass. Commit, push.

### Task 4: The live orders page

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/ordering/src/useFeed.ts`; modify `useLive.ts`, `useSounds.ts`, `sounds.ts`, `LiveOrders.tsx`, `OrderCard.tsx`, `liveOrders.test.tsx`, `sounds.test.ts`, `packages/i18n/src/*/ordering.ts`.
**Interfaces — Produces:**

```ts
// The asking loop of useLive, unchanged in behaviour: 3 s, given up after 10 s, everything again every 2 min.
export function useFeed<V extends { change_no: number }>(
  ask: (since: number, signal: AbortSignal) => Promise<{ data?: V; response: Response }>,
  merge: (held: V | null, next: V) => V,
  times?: { pollMs?: number; askMs?: number; fullMs?: number },
): { view: V | null; connection: Connection; refresh: () => void };
// `ask` comes from useCallback and `merge` from the module: a new one on each render would restart the loop.
// The live page's `merge` must carry `kitchen_silent_since` from each new answer.

export interface SoundRules<V> { hasNews: (before: V | null, after: V) => boolean; needsRepeat: (view: V) => boolean }
export function useSounds<V>(key: string, view: V | null, beeper: Beeper, rules: SoundRules<V>): { on: boolean; switchOn: () => void };
export function fullyReady(order: LiveOrder): boolean; // a dish is ready and every dish is ready or cancelled
```

- [x] Take in `main` with Branding and menu designs first (Global Constraints), then run `make check` once.
- [x] Tests, failing: in `sounds.test.ts` `one sound when an order becomes fully ready` (the last dish ready: yes; one of two: no; an order already served: no; first load: no; ready, undone, ready again: yes); in `liveOrders.test.tsx` `says that the kitchen screen is silent` (text with the minutes since then, gone when the field is absent) `marks a fully ready order`, and `a render does not ask again` (`useFeed`: one request in 3 seconds over several renders).
- [x] Take out `useFeed` and the rules; the existing tests of the page pass unchanged.
- [x] Texts in four languages: `ordering.kitchen_silent` "The kitchen screen has not answered for {n} min. Tell the kitchen about new orders.", `ordering.order_ready` "Ready to serve".
- [x] `scripts/quiet.sh pnpm check`: pass. Commit, push.

### Task 5: The kitchen screen

**Model:** Sonnet 5.6, `medium`.
**Files:** create `Kitchen.tsx`, `KitchenCard.tsx`, `kitchenApi.ts`, `kitchen.css`, `kitchen.test.tsx` in `packages/ordering/src`, `packages/i18n/src/{en,kn,hi,ta}/kitchen.ts`; modify `packages/ordering/src/useAct.ts` (`version_conflict`, `already_cancelled`, `not_in_kitchen`, `order_served` and `table_closed` each explained on the kitchen screen), `packages/i18n/src/index.tsx` and its test, `packages/dashboard-shell/src/{routes.ts,ShellLayout.tsx}` and its test, `apps/restaurant-dashboard/src/{routes,OrdersRoute}.tsx`, `routes.test.tsx`.
**Interfaces — Consumes:** `useFeed`, `useSounds`, `useAct`, `createBeeper`. **Produces:** `Kitchen({ rid, back, pollMs?, askMs?, fullMs?, beeper? })`; `LocaleScope({ locale, children })`, which gives its children a language and wraps them in `<div lang>` without touching the document or the login's language; `ShellRoute.bare?: true`, a page without header and navigation, still with the skip link and `main`.

- [x] Tests, failing, in `kitchen.test.tsx`: `shows orders oldest first with minutes in the kitchen`, `marks a dish to pack in words, not only in colour`, `sends what the cook saw` (body with `from`, `to`, quantity, takeaway), `Start all takes only new dishes`, `All ready shows only when nothing is new`, `undoes Start and Ready`, `keeps a cancelled dish until Seen`, `folds fully ready orders away`, `says that the order changed` (each of the five 409 codes: message, then the current state), `catches up after a lost connection`, `says that the login ended`, `speaks the kitchen's language while the account has another` (and changes it with the next answer), `falls back to English`, `shows a 200-character note in full`, `one sound for a new order, one for a cancelled dish, none for its own taps`. `LocaleScope`: `leaves the document's language alone`. Shell: `a bare page has no navigation`. Routes: Staff see Kitchen in the navigation; without `orders.handle` it is absent and the page refused.
- [x] Texts in four languages, words the kitchen reads at a glance: `kitchen.title` "Kitchen", `kitchen.back` "Back", `kitchen.start` "Start", `kitchen.start_all` "Start all", `kitchen.ready` "Ready", `kitchen.all_ready` "All ready", `kitchen.undo` "Undo", `kitchen.seen` "Seen", `kitchen.pack` "PACK", `kitchen.changed` "changed", `kitchen.being_made` "Being made", `kitchen.cancelled` "Cancelled", `kitchen.done_title` "Ready ({n})", `kitchen.empty` "No orders to make.", `kitchen.order_changed` "This order just changed. Look again.", and one label per button that names the dish, for screen readers.
- [x] Style: dish names at least 1.5 rem, buttons at least 48 px high, two columns from 800 px, no animation. A changed card does not move the others while a finger is on the screen: the order of the cards depends on `kitchen_at` only.
- [x] axe and no sideways overflow at 360, 800 and 1280 px; `scripts/quiet.sh pnpm check`: pass. Commit, push.

### Task 6: The language setting

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/ordering/src/KitchenLanguage.tsx`; modify `OrderingSettings.tsx`, `tablesApi.ts`, `tables.test.tsx`, `apps/restaurant-dashboard/src/Notices.tsx`, `ownerScreens.test.tsx`, `packages/i18n/src/*/{tables,notices}.ts`.
**Interfaces — Consumes:** `PUT …/ordering-settings/kitchen-locale`. **Produces:** `tablesApi(...).setKitchenLocale(next, from)`.

- [x] Tests, failing: `saves the kitchen's language` on both dashboards (each language in its own script, `from` sent), `keeps the other unsaved choices`, `tells that someone else changed it`, `the team's save is locked without a request`, and the Owner's notice with "Kitchen language" and the languages by name, never `en` or `kn` (`VALUES` in `Notices.tsx`).
- [x] Component, texts in four languages; `scripts/quiet.sh pnpm check`: pass. Commit, push.

### Task 7: Journey and documents

**Model:** Sonnet 5.6, `medium`.

- [x] Journey `kitchen` (Chromium, desktop and 800 px): the Owner picks Kannada; Staff open the kitchen screen; an order by hand with one of three portions to pack arrives; Start on one dish; Staff cannot cancel it on the live page, the Manager can; the cancelled dish stays until Seen; undo; All ready; the live page says "Ready to serve"; Served takes it off the screen. axe on each state. `inEveryLanguage` for the kitchen page, set through the kitchen's language. Rerun the journeys named above.
- [x] Documents: 02 E16 (screen part built) and FR-15.12 (Served takes the order off the kitchen screen), 03 (`mark-being-made` removed), 04 §5.12 (undo, what the screen shows) and §6 (the setting), 05 §3.13 (columns, `kitchen_screens`), 06 (stand-in row and "Left by Tables and ordering" for this task removed), 09, 12; `dev/trial/README.md` with the kitchen steps; `docs/STATUS.md`.
- [x] Left for later tasks, written in doc 06. **Bills and payments:** a paid order with dishes not ready stays on the kitchen screen. **Kitchen printing:** adds `kitchen_output`; a fetched ticket counts as being made only where there is no screen. **Ordering on the diner's phone:** a phone's takeaway mark after ordering goes through the same function, so the kitchen sees "changed" (D-188 (b)). **Moving and joining tables:** stamps the orders, so the screen shows the new table.

### Build-phase end checks

- [x] `scripts/quiet.sh make check`; `make migrate` and `make rlscheck`; the journeys `kitchen`, `live-orders`, `table-pin`, `tables`, `languages-layout`.

## Exit check

- An order entered on a phone arrives on the kitchen screen of a tablet, with a sound, in the kitchen's language; a typed request shows as written.
- One order of three portions, one to pack: the kitchen sees which one. A portion marked later shows as changed.
- After Start, Staff cannot cancel the dish, also by a direct call; a Manager and Counter access can.
- A cancelled dish shows until Seen. An order that waits for its PIN or for staff never shows.
- After ten minutes without a connection the screen shows every order it missed.
- With the tablet switched off and an order waiting, the live orders page says so within about a minute.
- The founder has tried it with a tablet and a phone.

## Evidence

- `GET /kitchen/live` with 80 orders of 3 dishes, since 0, on the local database: median 6.3 ms, slowest 9.2 ms of 51 (limit 20 ms).
- Journeys `kitchen`, `live-orders`, `table-pin`, `tables`, `languages-layout`: 14 runs passed in Chromium at 1280 and 360 px (the kitchen journey also at 800 px), axe on each kitchen state, the kitchen page in four languages. Firefox and WebKit: not run here. The seed has no Manager, so the journey cancels as the Owner.
