# Tables and ordering: implementation plan

## Now

- **Phase:** Finished. Merged to `main` on 2026-12-28 (pull request 44).
- **Next action:** none needed for the next task. Closing a table can be tried on real phones at any time, by the steps in [`dev/trial/README.md`](../../dev/trial/README.md).
- **Founder's trial (26 December, before `main` was merged in):** on a Windows laptop with Docker Desktop and two real phones, the first order with the PIN and the second phone at the same table worked. Closing a table: not tried by the founder; the automated tests close a table and check that the next guests see nothing of the last ones.
- **Migrations:** 00043 to 00045, above `main`'s highest (00028).
- **Checks (with `main`, Photos included, merged in):** `make check` passed; the 70 Playwright journeys passed in Chromium, desktop and 360 px; `make migrate` and `make rlscheck` passed on a fresh database. CI on the pull request passed, Firefox and WebKit included.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (this is not a subagent-driven task, CLAUDE.md). The build runs on Sonnet 5.6 at the effort of each task's **Model** line; the founder sets `/effort` first (doc 13 §6.6). Steps use checkbox (`- [ ]`) syntax. Each task ends with its quick checks, a commit with this file updated, and a push.

**Goal:** a phone at a restaurant's table orders after the waiter entered its PIN, and staff see and handle every order live on the dashboard.

**Architecture:** one new Go package `internal/ordering` holds tables, visits, phones, orders and calls. Every change of a table runs in one transaction that locks the table row first. Diners reach it through their own route group on the restaurant's host and a database role of their own. Screens ask every 3 seconds for what changed after the number they last saw.

**Tech stack:** as today; no new dependency. QR codes come from `internal/platform/qrsvg`.

**Spec:** doc 06 §1 (row Tables and ordering) and §1.1; doc 02 E15, FR-11.6; doc 04 §5.11 to §5.13, §6.3, §7 invariants 14, 18, 19, 26, 27, 32, 35, 36, 40, 42, 44; doc 05 §3.13; doc 12 (ordering and flood checks); D-114, D-115, D-121, D-122, D-124 to D-126, D-146, D-147, D-152, D-158, D-170, D-171, D-173, D-176.

## Global Constraints

- The repository is public: placeholders only in tests (`Masala Dosa`, `Table 4`, `Asha`).
- **Migrations 00043 to 00054**, expand-only (D-75): the release on `main` keeps working on the migrated database.
- **Capability checks by name** (invariant 12).
- **Lock order:** `dining_tables` row, `table_visits`, `visit_devices` (ascending ID), `orders`, `order_lines` (ascending ID), `order_feed` last. An order without a table starts at `orders`. Every function that changes any of these takes them in this order.
- **Times are compared on the server at each request** (`ordering.Settle`), never by a job: 5 minutes (Call the staff), 15 minutes (cancelled), 30 seconds (question to the main phone), 1 minute (wrong PINs). The job only cleans up.
- **Prices and names are read on the server** when the order arrives. A price from a diner's phone is not in the request schema.
- **Never in a log, an event or a staff answer:** a PIN, a phone's key, a customer's name or number, a cooking request's free text.
- **Another restaurant's table, visit, phone, order or call is 404.** A diner's answer never says that a table, visit or phone it may not see exists.
- **Diner routes answer only for `kind = 'test'` restaurants** that are not paused, until Ordering on the diner's phone; anything else is 404 (doc 06 §1.1, stand-ins).
- Every endpoint: a route rule, `openapi.yaml` (tags `tables`, `orders`, `public-ordering`), `openapitest.Check`, an isolation test and a permission test for each role that must be refused. Every event has a closed schema and a line in doc 09.
- Every new text exists in English, Kannada, Hindi and Tamil (D-139). Every view has loading, empty and error states; the first axe run at 360 px and desktop belongs to the screen's task.
- No change to `release.yml`, `deploy.yml` or `infra/`. No AWS command, no `tofu`, no deploy.

## Review Focus

1. **The diner reloads the page or locks the phone while the PIN shows:** the same PIN and order come back; no second order and no second PIN. Test: Task 5 `TestPinSurvivesReload`, Task 6 `TestFirstOrderRetryKeepsPhone`.
2. **The waiter types the right PIN for the wrong table:** refused with "This PIN is not for Table 4", counted as a wrong try, and nothing opens. Test: Task 5 `TestPinOfAnotherTableRefused`.
3. **A dish is sold out or its price changes between opening the page and sending:** the order is refused as a whole and names the dish; a changed price is taken from the server and shown in the answer. Test: Task 6 `TestSoldOutBetweenMenuAndOrder`, `TestPriceTakenAtSend`.
4. **The dashboard loses its connection for ten minutes or the login ends:** the page says so in a line that stays, then shows every missed order with one sound. Test: Task 8 `catches up after a lost connection`, `says that the login ended`.
5. **Two people act on one order at once** (one cancels, one confirms; both confirm): one clear result, the other sees the new state; never a cancelled dish in the kitchen. Test: Task 7 `TestConfirmRacesCancel`.

---

## Design notes

### Decided by the founder (2026-12-24)

| Point | Answer |
| --- | --- |
| How staff learn that a phone waits | One sound at once with the table, never the PIN |
| Phones waiting for a PIN at one table | At most 4 |
| After a No | The phone may ask the main phone again |
| Wrong PINs | After 5 in a row by one staff member at one table, that person waits 1 minute there; a colleague can still enter the PIN |
| Counter access when the Staff switch for orders is off | Still works |
| Marking food as served | One optional tap per order; nothing depends on it |
| Build | One build, one review, one pull request |

Approved together with the first four:

- The sound plays once per table, not once per phone. After "Call the staff" it repeats until someone responds.
- A fifth phone sees "Please ask the staff to take your order". So does a phone whose question went unanswered while 4 others wait.
- Staff clear all waiting phones of a table with one tap.
- The main phone sees one question at a time. A late Yes counts until the PIN is entered.
- An order staff enter by hand opens the table but connects no phone, so the first phone that orders still needs a PIN.

### Approaches considered

- *Live updates:* (a) each screen asks every 3 seconds with the last number it saw; (b) an open connection (server-sent events). (a) is chosen: doc 05 §3.13 plans for it, a lost connection needs no special case, and the server closes any request after 30 seconds today.
- *A diner's database access:* (a) `app_tenant` with checks in Go only; (b) a new login role, which needs a mapping on the server; (c) a role without login, `app_diner`, that the API switches to inside the transaction (`SET LOCAL ROLE`). (c) is chosen: the database itself limits a diner to one restaurant and to the ordering tables, and `menuly db roles`, which every deploy runs, creates it without a server change.
- *The PIN:* (a) store its keyed hash; (b) work it out from the server's key, the phone's ID and a counter. (b) is chosen: the phone can show the same PIN after a reload, and no PIN is stored at all.

### Calls made in this plan, approved by the founder (2026-12-24)

1. **Everyone with the live orders page open hears the sound.** The page keeps the phone's screen on where the browser allows it. A phone in a pocket with its screen off makes no sound; the restaurant needs one open screen.
2. **"Someone responds" to "Call the staff"** means a tap on "On my way", the PIN entered, or Clear.
3. **Limits against floods:** an order has at most 50 lines, 50 of one dish and a request text of 200 characters; a connected phone sends at most 10 orders in 5 minutes; one internet address sends at most 60 orders, calls and answers a minute, since all guests on the restaurant's Wi-Fi share one; after a No, a phone waits 1 minute before it may ask again; one waiter call at a time per table; at most 100 tables per restaurant.
4. **Who does what:** Owners, Managers and the Menuly team set up tables and where orders go. Whoever may take orders enters PINs, chooses, hands over and removes phones, confirms, marks takeaway, answers calls and taps Served. Owners and Managers give Counter access. It is off for everyone at the start.
5. **Confirming** covers a whole order; a dish that is not possible is cancelled by itself first. Confirming sends the order on to the kitchen in the same step. An order staff enter by hand counts as confirmed, so it goes to the kitchen at once on both routes.
6. **Cancelling** asks for a reason (Sold out, Ordered by mistake, Customer changed their mind, Other with a text) and a second tap. A dish on an order marked Served counts as cooked, so Staff without Counter access cannot cancel it under the default setting.
7. **Served can be undone** with one tap.
8. **Close table:** always possible when nothing on the table is left to pay (nothing ordered, or everything cancelled). With dishes on it, only at a test restaurant, until Bills and payments exists. A table never closes by itself when its last dish is cancelled, so the guests keep their phones connected.
9. **Ready-made cooking requests:** Less spicy, Extra spicy, No onion, No garlic, Less oil, Less salt, No sugar, No ice. Claude writes the Kannada, Hindi and Tamil words, and a Platform Owner approves them on the existing words page; until then diners see the English word.
10. **Ordering can be switched on** only when the menu says whether prices include tax (D-131), and that setting cannot go back to "not specified" while ordering is on. **Switching ordering off** stops new orders from phones, drops the orders that still wait for a PIN, and opens no new table; staff finish the open tables, also by hand.
11. **A takeaway customer's name** is deleted 30 days after the order was placed, or 30 days after it was marked Served or cancelled when that is later. The bill sets this date once Bills and payments exists.
12. **The restaurant's own QR is not part of this task.** `/q/{code}` answers table codes only; Public menu and QR adds the restaurant's code to it.

Known limits: someone who clears the browser counts as a new phone and can ask again; a prank from outside can still make a sound until staff clear it, and a table whose QR is misused gets a new QR by removing the table and adding it again.

### Data (doc 05 §3.13 with these changes)

- `order_sources`: as doc 05. Seeded: `table`, `takeaway`, `home`, `counter` (`own`, live), `swiggy`, `zomato`, `zaaroz` (`outside`, not live), `wangoz` (`outside`, not live, not in use).
- `ordering_settings`: `ordering_on`, `order_route`, `cancel_rule` only. Kitchen and split columns come with their tasks.
- `dining_tables`: `label` unique per restaurant among tables not removed, without regard to case; `qr_code` 12 characters of lower-case base32 from 60 random bits.
- `visit_devices`: no `pin_hash`; `pin_round int NOT NULL DEFAULT 0`. States: `waiting_for_pin`, `asking_main_phone`, `connected`, `refused`, `expired`, `turned_away`, `removed`, `ended`. `turned_away`: no place among the 4, or cleared by staff; its order's lines are cancelled in the same step as `system` with the reason `turned_away`, whatever the cancel setting, and a late Yes no longer counts. Adds `staff_answered_at` for note 2.
- `table_pin_tries (restaurant_id, table_id, user_id, wrong_count, locked_until)`, primary key on the first three.
- `orders`: as doc 05 without `packing_*`, `record_*` and `order_record_lines` (Bills and payments, Delivery orders); adds `served_at`, `served_by`, `confirmed_at`, `confirmed_by`.
- `order_lines`: as doc 05; no `served` state, since Served belongs to the order.
- `order_line_requests`, `order_contacts` (`customer_name`, `phone`, `delete_after`), `waiter_calls`: as doc 05.
- `order_feed (restaurant_id PRIMARY KEY, change_no bigint)`; `change_no` also on `table_visits`, `visit_devices`, `orders`, `waiter_calls`. A change adds 1 to the restaurant's row as its last statement and stamps the rows it changed. The row lock makes numbers visible in order, so a screen never misses one.
- `restaurant_memberships.counter_access`, `counter_access_by`, `counter_access_at`.
- `counter_capabilities (capability)`, written by `menuly migrate up` from `authz.CounterCapabilities`. The view `member_capabilities` becomes `(role capabilities without switched-off ones) UNION (counter capabilities of members with counter_access)`.
- `audit_logs.actor_kind` also accepts `customer`; `vocab_terms.kind` also accepts `cooking_request`.
- Row-level security as everywhere. `app_diner`: `tenant_isolation`-style policies on every table it is granted: the ordering tables, `restaurants`, the menu, offer and translation tables the menu reader uses, and `audit_logs`. Grants: `SELECT` on tables, visits, phones, orders, lines, requests, calls, `ordering_settings`, `order_feed` and the menu reader's tables; `INSERT` on phones, orders, lines, requests, calls and `audit_logs`; `UPDATE` on the state, time and `change_no` columns of visits, phones, orders, lines and calls, on `order_feed.change_no`, and on `dining_tables.locked_at` (a column that exists so that the role may lock the row). Nothing on users, memberships, contacts or tries, and no write on settings. `app_public` gets `SELECT (restaurant_id, qr_code, removed_at)` on `dining_tables` with a `public_read` policy.
- The restaurant's `order_feed` row is created with its first table or first saved setting, whichever comes first.

### Capabilities

| Capability | Owner | Manager | Staff | Counter access | Internal counterpart |
| --- | :-: | :-: | :-: | :-: | --- |
| `orders.handle` (switch `staff.orders` removes it from Staff) | ✓ | ✓ | ✓ | ✓ | — |
| `orders.cancel` (any dish before the bill) | ✓ | ✓ | ✗ | ✓ | — |
| `tables.manage` (tables, ordering on or off, where orders go) | ✓ | ✓ | ✗ | ✗ | `restaurants.tables.manage` (Platform Owner, Menuly Admin) |
| `orders.cancel_rule.manage` | ✓ | ✗ | ✗ | ✗ | `restaurants.cancel_rule.manage`, only while onboarding |
| `members.counter_access.manage` | ✓ | ✓ | ✗ | ✗ | — |

Staff without `orders.cancel` cancel by the setting: `staff`: any dish; `managers`: none; `until_cooking`: while the line is `waiting_for_staff`, `confirmed` or `in_kitchen` and its order is not served.

### Routes

Restaurant dashboard, below `/api/restaurants/{rid}`; the first four rows also below `/api/admin/restaurants/{rid}` with the internal capability. After onboarding a change by the team needs the restaurant's recorded request (`teamchange.Gate`) and the Owner is told (D-144). `/ordering-settings` (tag `tables`) and `/counter-access` (tag `orders`) are added to the list of doc 06 §1.1 in Task 1:

| Method and path | Capability |
| --- | --- |
| `GET /tables`, `POST /tables` (`labels[]`, 1 to 100), `PATCH /tables/{tid}` (`label`), `DELETE /tables/{tid}` (409 `table_in_use` while a visit is open) | `tables.manage` |
| `GET /tables/{tid}/qr?format=svg\|png` | `qr.download` (internal: `restaurants.tables.manage`) |
| `GET /ordering-settings`, `PUT /ordering-settings` (`ordering_on`, `order_route`, `from`; 409 `tax_display_missing`, `version_conflict`) | `tables.manage` |
| `PUT /ordering-settings/cancel-rule` (`cancel_rule`, `from`) | `orders.cancel_rule.manage` |
| `GET /counter-access`, `PUT /counter-access/{mid}` (`is_on`, `from`; 409 `not_staff`) | `members.counter_access.manage` |
| `GET /orders/live?since=` | `orders.handle` |
| `GET /orders/menu` (dishes to order, on request ones included) | `orders.handle` |
| `POST /orders` (`client_order_id`, `source` `table`, `takeaway` or `counter`, `table_id`, `customer_name`, `lines[]`) | `orders.handle` |
| `POST /orders/{oid}/confirm`, `PUT /orders/{oid}/served` (`is_served`) | `orders.handle` |
| `PUT /orders/{oid}/lines/{lid}/takeaway` (`from_quantity`, `quantity` to pack; splits the line; 409 `version_conflict` when the line has changed) | `orders.handle` |
| `POST /orders/{oid}/lines/{lid}/cancel` (`reason_code`, `reason`) | `orders.handle`, then the cancel rule |
| `POST /tables/{tid}/pin` (`pin`; 422 `pin_wrong` with `tries_left`, 429 `pin_locked` with `retry_at`) | `orders.handle` |
| `POST /tables/{tid}/clear-waiting`, `POST /tables/{tid}/on-my-way`, `POST /tables/{tid}/close` (409 `table_not_empty`) | `orders.handle` |
| `POST /table-phones/{pid}/make-main`, `POST /table-phones/{pid}/remove`, `POST /tables/{tid}/remove-phones` | `orders.handle` |
| `POST /waiter-calls/{cid}/on-my-way` | `orders.handle` |

Diners, on `{slug}.<domain>`; the phone's key travels as `Authorization: Bearer`, which Caddy never writes to its log:

| Method and path | Who |
| --- | --- |
| `GET /api/public/tables/{code}` (restaurant and table name, menu, cooking requests) | anyone |
| `POST /api/public/orders` (`table_code`, `client_order_id`, `lines[]`) | any phone; it makes its own random 256-bit key before its first send, the server stores the hash, and an unknown key makes a new phone |
| `GET /api/public/table-phones/me` (state, PIN while waiting, times, own orders, the open question on the main phone) | the phone |
| `POST /api/public/table-phones/me/call-staff` (409 `too_early` before 5 minutes) | a waiting phone |
| `POST /api/public/table-phones/{pid}/answer` (`allow`), `POST /api/public/table-phones/{pid}/make-main` | the main phone |
| `POST /api/public/waiter-calls` | a connected phone |

`GET /q/{code}` on the main site: 302 to `https://{slug}.<domain>/t/{code}`, `Cache-Control: no-store`; 404 for an unknown or removed code.

### Events (doc 09)

`table.created`, `table.renamed`, `table.removed`, `ordering_settings.changed`, `cancel_rule.changed`, `member.counter_access_changed`, `table_visit.opened`, `table_visit.closed`, `table_phone.connected` (`via` `pin` or `main_phone`), `table_phone.refused`, `table_phone.expired`, `table_phone.removed`, `table_phone.main_changed`, `table_phone.waiting_cleared`, `table_pin.locked`, `order.placed`, `order.confirmed`, `order.served_changed`, `order_line.takeaway_changed`, `order_line.cancelled` (`reason_code`, never the text), `waiter_call.made`, `waiter_call.answered`. Payloads hold IDs, counts, amounts in paise and codes only.

### Screens

| Screen | Where | Needs |
| --- | --- | --- |
| Live orders | `/r/:rid/orders`, first in the navigation | `GET /orders/live`; tables with waiting phones on top, then calls, orders waiting for staff, orders in work, each with "Not paid" until Bills and payments fills in the payment; served ones folded away |
| Take an order | `/r/:rid/orders/new` | `GET /orders/menu`, open tables; table, counter or phone call |
| Tables and QR codes | `/r/:rid/tables`, and on the admin restaurant page | tables, QR downloads, ordering on or off, where orders go, the cancel setting |
| Members | existing | a Counter access switch on each Staff row |
| Test page for phones | `/t/:code` on the restaurant's host | the diner routes; marked as a test page, `noindex` |

```
Table 4   Phone waiting for PIN · 2 min        Table 7   Waiting for staff · 1 min
          2 Masala Dosa, 1 Filter Coffee                 1 Idli  (to pack)  "less spicy"
          [ Enter PIN ]  [ Clear ]                       [ Confirm ]  [ Cancel a dish ]
```

Journeys rerun: `role-switches`, `team`, `admin-members`, `restaurant-onboarding`, `quick-update`.

## File structure

| Path | Holds |
| --- | --- |
| `services/api/migrations/00043_ordering_base.sql` | sources, settings, tables, actor kind, cooking requests |
| `services/api/migrations/00044_counter_access.sql` | the membership columns, `counter_capabilities`, the view |
| `services/api/migrations/00045_visits_orders.sql` | visits, phones, tries, orders, lines, requests, contacts, calls, feed, `app_diner` grants |
| `services/api/internal/ordering/{sources,tables,settings,menu,visits,phones,pin,orders,lines,calls,live,cleanup}.go` | one subject each; `store/` and `queries.sql` as in other packages |
| `services/api/internal/ordering/{staff_handlers,diner_handlers,redirect}.go` | HTTP |
| `services/api/internal/authz/diner.go` | the `Diner` access rule |
| `services/api/internal/platform/db/diner.go` | `InDinerTx` |
| `packages/ordering/` | live orders, order entry, tables and settings screens, sounds |
| `packages/i18n/src/{en,kn,hi,ta}/{ordering,tables}.ts` | texts |
| `apps/public-menu/src/test-table/` | the test page |
| `e2e/journeys/{table-pin,live-orders,tables}.spec.ts` | journeys |

## Tasks

### Task 1: Sources, tables and settings

**Model:** Sonnet 5.6, `high`.
**Files:** create migration 00043, `ordering/{sources,tables,settings,staff_handlers,redirect}.go` with tests; modify `authz/{capabilities,roles,routes}.go`, `httpserver/server.go`, `qrsvg`, `openapi.yaml`, `audit/events.go`, docs 04 §6 and 09.
**Interfaces — Produces:**
`ordering.Service{Pool *pgxpool.Pool; Keys Keys; Domain string; Now func() time.Time; Logger *slog.Logger}`;
`(*Service) CreateTables(ctx, scope db.Scope, labels []string) ([]Table, error)`; `RenameTable`, `RemoveTable`;
`Settings{On bool; Route string; CancelRule string}`, `LoadSettings(ctx, tx pgx.Tx, rid uuid.UUID) (Settings, error)` (defaults without a row: off, `staff_first`, `until_cooking`);
`qrsvg.PNG(content string, pixels int) ([]byte, error)`.

- [x] Tests, failing: `TestNewSourceIsDataOnly` (`testapp` is added as a row), `TestQRCodeNeverReused` (remove a table, 1,000 new codes differ; the old one is 404), `TestTableLabelUniqueAmongOpen`, `TestOrderingNeedsTaxDisplay` (409 `tax_display_missing`), `TestTaxDisplayStaysWhileOrdering` (both orders and both at once; both paths lock the `restaurants` row), `TestCancelRuleOwnerOnly`, `TestInternalCancelRuleOnlyWhileOnboarding`, `TestTeamNeedsRequestAfterOnboarding`, `TestTableRedirect` (302 with `no-store`; retired slug goes to the current host; unknown and removed 404), `TestQRPNGScans` (decodes to the link at 1,024 px).
- [x] Migration, services, handlers, routes for both dashboards, contract, events; isolation and permission rows in the suites.
- [x] `make migrate`, `make rlscheck`, the package tests, lint.

### Task 2: Counter access

**Model:** Sonnet 5.6, `high`.
**Files:** migration 00044; `authz/counter.go`, `authz/{switches,accessset}.go`; `tenancy/{counteraccess,members}.go`, `queries.sql`.
**Interfaces — Produces:** `authz.CounterCapabilities []Capability` (`orders.handle`, `orders.cancel`); switch `staff.orders` with `Available: true`, `Capabilities: {OrdersHandle}`; `GET /counter-access` lists the Staff members with `is_on`; the existing member answers do not change.

- [x] Tests, failing: `TestCounterAccessWorksWithSwitchOff`, `TestSwitchOffStopsStaffWithoutIt` (next request, no new login), `TestCounterAccessOnlyForStaff` (409 `not_staff`; a Staff member made Manager, removed or invited again loses the flag), `TestStaffCannotGiveCounterAccess`, `TestPreviousReleaseReadsCapabilities` (the view's columns and the rows of members without the flag are unchanged).
- [x] Migration, sync in `menuly migrate up`, handler, event; quick checks and `make rlscheck`.

### Task 3: Visits, orders and the diner's role

**Model:** Sonnet 5.6, `high`.
**Files:** migration 00045; `platform/db/{diner.go,roles.sql}`; `authz/{diner,routes}.go`; `httpx` as needed; `ordering/visits.go`.
**Interfaces — Produces:**
`db.InDinerTx(ctx, pool Beginner, restaurantID uuid.UUID, fn func(pgx.Tx) error) error` (sets the restaurant, then `SET LOCAL ROLE app_diner`);
access rule `authz.Diner` with a Reason, only in the new table `Routes.Restaurant`; it resolves the host's current slug, checks `kind = 'test'` and `dashboard_access = 'full'` (a paused restaurant is 404), refuses a new order with 409 `ordering_off` while ordering is off, the exact Origin of that host on unsafe methods, and puts `ordering.Diner{RestaurantID uuid.UUID; Key []byte}` in the context;
`lockTable(ctx, tx, rid, tableID) (tableRow, error)`; `bump(ctx, tx, rid) (int64, error)` for the feed;
`Settle(ctx, tx pgx.Tx, t tableRow, now time.Time) error`.

`Settle` runs in every table transaction after `lockTable`, in this order: waiting phones older than 15 minutes become `expired` and their order is cancelled by `system`; the question at the head of the queue older than 30 seconds becomes `waiting_for_pin` with a new round and `waiting_since = asked_at + 30 s`, or `turned_away` when 4 wait; the next phone in the queue (oldest `waiting_since` first) gets `asked_at = now`; without a main phone, the connected phone with the oldest `connected_at` becomes main, or, with none connected, the queue moves to `waiting_for_pin`, the first 4 places filled. It repeats until nothing changes, so a table nobody touched for an hour ends in the same state as one settled every second. Every diner function runs as `app_diner` in the tests.

- [x] Tests, failing: `TestOrderFromNewSource` (an order of a source added only as a row) and `TestOutsideNumberUniquePerSource`, `TestDinerRoleReach` (as `app_diner`: users, memberships, contacts and another restaurant's rows are refused or empty; `RESET ROLE` state never leaks into the pool's next transaction), `TestDinerRouteOnlyForTestRestaurants`, `TestDinerRoutePausedRestaurant`, `TestOrderingOffFinishesOpenTables`, `TestDinerForeignOrigin403`, `TestOneOpenVisitPerTable`, `TestMainPhoneIsConnected` (constraint trigger, invariant 44), table test `TestSettle` with one case per sentence above and a gap of one hour, `TestFeedNumbersInCommitOrder` (20 concurrent writers; a reader that polls sees each change once).
- [x] Migration, role, access rule, `Settle`; `make migrate`, `make rlscheck`, quick checks.

### Task 4: The menu to order from

**Model:** Sonnet 5.6, `medium`.
**Files:** `ordering/menu.go`; the vocabulary page's and its approval code's list of kinds (the `cooking_request` words themselves are seeded in Task 1).
**Interfaces — Produces:** `Menu(ctx, tx pgx.Tx, rid uuid.UUID, o MenuOptions) (MenuView, error)` with `MenuOptions{Staff bool; Now time.Time}`; `PriceLine(ctx, tx, rid, in LineInput, o MenuOptions) (PricedLine, error)`, the only function that reads a price for an order. `LineInput{ItemID, PriceEntryID uuid.UUID; Quantity int; Takeaway bool; RequestCodes []string; Note string; TypedPaise int64}`.

- [x] Tests, failing: `TestMenuShowsOnlyApproved` (draft, hidden, hidden category, archived and sold-out dishes are not orderable), `TestOfferOnlyWhileValid` (one second before the start, inside, at the end; an offer no longer below the price is ignored), `TestOnRequestOnlyForStaff` (diner: absent from the menu, 422 `price_on_request` in an order; staff: `TypedPaise` required, above ₹0 and at most ₹10,00,000), `TestTypedPriceRefusedForListedDish`, `TestUnapprovedWordShowsEnglish`, `TestNamesInFourLanguagesAreCopied`.
- [x] Implement; `EXPLAIN` on the 300-item menu noted under Evidence.

### Task 5: The table PIN and the phones

**Model:** Sonnet 5.6, `high`.
**Files:** `ordering/{pin,phones,diner_handlers,staff_handlers}.go`; `identity/token.go` (a derived key).
**Interfaces — Consumes:** `Settle`, `lockTable`, `bump`, `InDinerTx`, `PriceLine`. **Produces:**
`identity.Keys.TablePIN []byte` (HKDF info `menuly table pin v1`);
`PIN(key []byte, phone uuid.UUID, round int) string`: HMAC-SHA256 over the phone ID and round, first 8 bytes modulo 10,000, four digits; `assignRound` raises the round until the PIN differs from the other waiting phones of the table and from the phone's previous one;
`EnterPIN(ctx, scope db.Scope, tableID uuid.UUID, pin string) (PhoneResult, error)`; `Answer(ctx, d Diner, phone uuid.UUID, allow bool) error`; `MakeMain`, `RemovePhone`, `RemoveAllPhones`, `ClearWaiting`, `CallStaff`, `OnMyWay`, `CloseTable`, `Me(ctx, d Diner) (PhoneView, error)`.

- [x] Tests, failing, for the PIN: `TestFirstPinMakesMainPhone`, `TestTwoPinsAtOnce` (two goroutines: one main phone, the other is asked for on it), `TestWrongPinCounts` (5 wrong → 429 for that person and table; a colleague's right PIN works; after 60 seconds free again; a right PIN resets the count; the count is saved although the request fails), `TestOldPinRefused` (after expiry, after the main phone was asked, after use, after closing), `TestPinOfAnotherTableRefused`, `TestForeignTablePin404`, `TestPinSurvivesReload`, `TestFifthPhoneTurnedAway`, `TestTurnedAwayCancelsOrder` (fifth phone, silence with 4 waiting, main phone gone, Clear), `TestPinNeverInStaffAnswerLogOrEvent`.
- [x] Tests, failing, for the phones: `TestYesNoAndSilence`, `TestLateYes`, `TestRefusedPhoneAsksAgain` (after 1 minute; earlier 429 `ask_later`), `TestOneQuestionAtATime`, `TestHandOver`, `TestRemovedMainPhoneFollowedByNext`, `TestRemoveAllNeedsPinAgain`, `TestRemovedPhoneKeepsDishes`, `TestCallStaffAfterFiveMinutes`, `TestCloseDisconnectsAll`, `TestNextVisitSeesNothing`, `TestPhotoOfQRNeverReachesKitchen` (both routes: no PIN and no Yes leaves every line `cancelled` after 15 minutes).
- [x] Implement; security-relevant answers checked against the contract; quick checks with `-race`.

### Task 6: Sending orders

**Model:** Sonnet 5.6, `high`.
**Files:** `ordering/{orders,diner_handlers,staff_handlers}.go`.
**Interfaces — Produces:** `PlaceDiner(ctx, d Diner, in DinerOrder) (Placed, error)`; `PlaceStaff(ctx, scope db.Scope, in StaffOrder) (Placed, error)`.

Where the lines start:

| Sent by | `staff_first` | `kitchen` |
| --- | --- | --- |
| A phone's first order, PIN entered | `in_kitchen` | `in_kitchen` |
| A phone let in by a Yes; any later order | `waiting_for_staff` | `in_kitchen` |
| Staff, for a table, counter or phone call | `confirmed`, passed on to `in_kitchen` in the same step (`confirmed_by` is the staff member) | `in_kitchen` |

- [x] Tests, failing: `TestRouteTable` (the table above), `TestFirstOrderRetryKeepsPhone` (the answer to a first order is lost; the retry shows the same phone, order and PIN), `TestRepeatedSendIsOneOrder` (same `client_order_id` twice and at once; another phone's ID is 409 without details), `TestTwoPhonesOrderAtOnce`, `TestOneWaitingOrderPerPhone`, `TestSoldOutBetweenMenuAndOrder` (422 `item_unavailable` with the item IDs, nothing saved), `TestPriceTakenAtSend`, `TestHandOrderOpensTableWithoutPhone`, `TestCounterOrderHasNameAndNoTable`, `TestOrderLimits` (51 lines, 51 pieces, 201 characters, the 11th order in 5 minutes → 429), `TestAddressLimit` (the 61st unsafe public request in a minute → 429; reading is free), `TestOrderAfterCloseRefused`.
- [x] Implement; quick checks.

### Task 7: Handling orders and calls

**Model:** Sonnet 5.6, `high`.
**Files:** `ordering/{lines,calls,live,cleanup}.go`; `cmd/menuly/{admin,main}.go`.
**Interfaces — Produces:** `Confirm`, `SetServed`, `SetTakeaway(ctx, scope, order, line uuid.UUID, from, pack int) error`, `CancelLine(ctx, scope, actor Actor, order, line uuid.UUID, r Reason) error`, `CallWaiter`, `AnswerCall`; `Live(ctx, scope db.Scope, since int64) (LiveView, error)` with `LiveView{ChangeNo int64; Now time.Time; Tables []TableCard; Orders []OrderCard; Calls []CallCard}`: with `since = 0` everything open, otherwise only what changed, closed ones included, read in one `REPEATABLE READ` transaction; `ordering.PeriodicJobs()`: every minute settle tables with overdue phones, once a day delete contacts past `delete_after` and phones and calls 30 days after their visit; `menuly admin mark-being-made --line <id>`, refused unless `kind = 'test'`.

- [x] Tests, failing: `TestCancelRules` (three settings × Staff, Counter access, Manager, Owner × before cooking, being made, order served), `TestCancelNeedsReason`, `TestConfirmRacesCancel`, `TestSplitForTakeaway` (3 portions, pack 1 → lines of 2 and 1, same price and requests; refused from `being_made` on; the same request twice splits once), `TestServedCanBeUndone`, `TestOneOpenCallPerVisit`, `TestCallEndsWithVisit`, `TestLiveOnlyChanges`, `TestLiveCatchesUp`, `TestLiveHasNoPinOrKey`, `TestCleanupTwiceIsHarmless`, `TestContactDeletedAfter30Days` (back-dated: served, cancelled, and never marked Served).
- [x] Implement; measure `GET /orders/live` with 40 open tables and note it under Evidence.

### Task 8: Live orders page

**Model:** Sonnet 5.6, `high`.
**Files:** `packages/ordering/src/{useLive,sounds,LiveOrders,PinEntry,Phones,CancelDish}.tsx`; the restaurant route table; texts.
**Interfaces — Produces:** `useLive(rid): { view, connection: "ok" | "lost" | "signed_out" }`, asking 3 seconds after each answer, merging by ID; `nextSound(before: LiveView | null, after: LiveView): "none" | "once" | "repeat"`.

- [x] Tests, failing: `nextSound` table (first phone at a table: once; second phone waiting at the same table: none; any new order that goes to the kitchen, by phone or by hand: once; staff called, waiter call or order waiting for staff: repeat every 10 seconds until handled, also on the first load; anything else on the first load: none); `asks for one tap before sound`; `catches up after a lost connection`; `says that the login ended`; `enters a PIN and shows the tries left`; `counts minutes from the server's time, not the device's`; `cancel asks twice`; `hides Cancel where the rule refuses it`.
- [x] Build; first axe run at 360 px and desktop; look at it in the four languages.

### Task 9: Taking an order, tables and settings

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/ordering/src/{TakeOrder,Tables,OrderingSettings}.tsx`; `dashboard-shell/src/MembersPanel.tsx`; both route tables; texts.

- [x] Tests, failing: `a double tap sends one order` (one `client_order_id` until it succeeds), `asks for a price on request`, `needs a name without a table`, `marks one of three to pack`, `adds tables 1 to 12 in one step`, `downloads the QR as PNG and SVG`, `says why ordering cannot be switched on`, `shows Counter access on Staff rows only`.
- [x] Build; first axe run; four languages.

### Task 10: The test page for phones

**Model:** Sonnet 5.6, `medium`.
**Files:** `apps/public-menu/src/test-table/`; `apps/public-menu/src/App.tsx` (path `/t/:code`); `dev/Caddyfile` (serve the public menu app and `/api/public/*` on restaurant hosts, `/q/*` on the main site).

- [x] Tests, failing: `keeps its key and order after a reload`, `shows the PIN, Call the staff and the end`, `asks Allow this phone with Yes and No`, `says Please ask the staff when turned away`, `shows Disconnected after closing`.
- [x] Build it plain: text, buttons, a line "Test page", `noindex`; the key in `localStorage` under the table's code. It is removed in Ordering on the diner's phone.

### Task 11: Journeys and documents

**Model:** Sonnet 5.6, `medium`.

- [x] Journeys: `table-pin` (two phones and a waiter: PIN, Yes, No, silence with a moved clock, close, next guests), `live-orders` (staff first, confirm, cancel with and without Counter access, takeaway mark, waiter call), `tables` (set up, QR link opens the test page). Rerun the journeys named above.
- [x] Documents: the founder's answers in the register (D-170, D-171, D-176 and a new entry for the calls above); docs 02 E15, 03 (route groups, diner role, polling), 04 §5.11 to §5.13 and §6, 05 §2 and §3.13, 06 (this row, stand-ins, left for later tasks), 08 OR-15, 09, 12; `docs/STATUS.md`.
- [x] Left for later tasks, written in doc 06: Bills and payments replaces Close table and sets `delete_after`; Kitchen screen replaces `mark-being-made`; Ordering on the diner's phone opens the diner routes beyond test restaurants, reads the published menu and removes the test page; Public menu and QR adds the restaurant's code to `/q/`.

### Build-phase end checks

- [x] `scripts/quiet.sh make check`; `make migrate` and `make rlscheck`; `scripts/quiet.sh make e2e`.

## Exit check

- A phone at a table orders; the page makes a sound; the waiter enters the PIN; the order is with the kitchen and the phone is the main phone.
- A second phone is let in by Yes, dropped by No and gets a PIN after 30 seconds of silence.
- A photo of the QR used from outside never reaches the kitchen, on either route.
- Every order, by phone, by hand, at the counter or by phone call, shows live with a sound, also after a lost connection.
- Each cancel setting is enforced by the server, with and without Counter access.
- After closing, the next guests see nothing of the last ones.
- A repeated send creates one order; another restaurant's table is 404.
- A new delivery app is added as a row, without a schema change.
- The founder has tried it with two phones and a laptop. Done on 26 December; closing a table was not part of it (Now).

## Evidence

- **Final review (fresh code, security and spec reviewers):** fixed, each with a test seen failing first: a sold-out dish not named, a changed price not told, a hanging request, changes an open live page missed, "Log in again" doing nothing, the sound going off after taking an order, a late Yes not offered, no limit on the queue for the main phone, old orders in the live answer, a repeated send at another table, unconfirmed diet details shown, cooking requests only in the menu's languages, fifty of one dish over several lines, and the smaller faults of the screens. Known and left: a guest can call the staff only once per wait; Served can be set on a closed table's order, and undone and then cancelled by Staff (both are in the audit log); the text typed for "Other" is not shown on the card; a Manager without the members switch cannot open the Counter access screen; a turned-away phone's order is saved and has no cancel event; guest reads have no per-address limit until ordering opens to real restaurants (doc 06).

- **Menu queries, 300 approved dishes with three translations each, as `app_diner` (local Postgres 16):** dishes 0.7 ms, prices 0.4 ms, translations 0.4 ms, words 0.1 ms. One restaurant's rows are the whole table here, so the plans read it in full; no index added.

**`GET /orders/live`** with 40 open tables and 80 orders of 3 dishes, in a test with the contract check: 9 ms for everything, 2.5 ms when nothing changed; the orders query takes 0.1 ms. No index added.
- Browser check of the live orders, take-order, tables and members screens (chromium, 1280 and 360 px): the journeys `tables` and `live-orders` pass with axe and no sideways overflow in English, Kannada, Hindi and Tamil. A waiting phone on the live page is checked by the `table-pin` journey.

### Choices made while building

The founder asked for the recommended choice without waiting. Each is a Recommendation **[R]**; "If wrong" says what changes.

**What a user can see**

| Choice | If wrong |
| --- | --- |
| Served can be undone, and Staff can then cancel the dish (D-187 confirms both); each step is in the audit log | A served, unpaid dish can leave a table until billing exists |
| At most four phones wait for the main phone's answer, apart from the four PIN places | One condition |
| Clearing the waiting phones takes a second tap, since it cancels orders (D-173) | One button |
| Closing or removing a table turns away the phones that still wait there | A guest who had just scanned sends again |
| Nothing of a closed table's order can be changed | A late correction needs a new rule |
| Counter and takeaway orders are taken while ordering is off | One check |
| An order without a table leaves the live page after 24 hours, until billing closes it | One value |
| The live page reads everything again every 2 minutes | One value |
| "Until cooking starts" includes a dish whose phone is not yet let in | One state |
| Staff who take orders see a takeaway customer's name and a typed cooking request | Hide two fields |
| Items to pack on a sent order are a number choice on each dish | Restyle |
| A 403 or 404 on the live list says the person cannot see the orders, and the page keeps asking | One message |
| An order with no answer is sent again unchanged, and the screen is locked until then | One extra tap |
| "Take an order" is opened from the live page, not the navigation | One navigation entry |
| New tables are named with a word and a number, renamed one by one | Restyle |
| After onboarding only the Owner changes the cancel setting; the team is refused | One check |
| The test page has no cooking requests, notes or to-pack choice | The trial cannot send a request from a phone |
| The test page has its own words in four languages, and a dish shows name and price only | Move the words; add two fields |

**Build and design**

| Choice | If wrong |
| --- | --- |
| A turned-away phone's order is saved as cancelled; no limit yet on filling the database or on guest reads (doc 06) | Database growth or slow dashboards from a test restaurant's code |
| The QR redirect is not in the API description, since it has no success answer | One path |
| The order change counter is created with the table settings | None |
| Cooking-request words are a vocabulary kind from the first task, since their seed needs it | None |
| The QR picture test compares the code matrix; it does not decode the picture | A drawing fault only a real scanner sees |
| Waiting phones and timeouts settle in time order, at each request | None |
| All lines of an order are priced from one read of the menu | None |
| Staff-only order routes answer 404 to team members | None |
| The every-minute job only expires waiting phones; requests move a phone to a PIN, since the worker has no PIN key | None seen |
| The test command that marks a dish as being made writes no event | No audit line for a test command |
| The order menu for staff includes the tables, since Staff cannot read the tables list | None |
| The settings answer says whether the tax setting is set | One field |
| The browser test workflow has two more local host names | Revert one line |
| The four-language and layout journeys share one helper file | None |

**Known faults, left for later**

- A guest can call the staff only once per wait, and "Someone is on the way" can outlast a new wait.
- Served can be set on an order of a closed table.
- The typed text of an "Other" request is saved but not shown on the order.
- A Manager without the members switch cannot open the screen that holds Counter access.
- A phone turned away on arrival records no cancel event.
- The sound button does not come back if the browser stops audio for good.
- The team's proof check runs just before the restaurant lock: a race of milliseconds with the onboarding approval.
- The test command that marks a dish as being made takes its locks in another order and could block with a cancel.
- The box for renaming a table keeps the name the screen first read, so saving it can undo another person's rename.
- No test sends several wrong PINs at once; the table lock is what makes the count safe.

