# Publishing: implementation plan

> **For agentic workers:** use superpowers:subagent-driven-development, one task at a time. Each implementer subagent runs on Sonnet 5.6 at the effort its task names. Steps use checkboxes (`- [ ]`).

**Goal:** an Owner or Manager puts the menu live, every later Save is live within a minute, and Menuly can go back to an earlier version, pause the menu and keep track of the trial.

**Specification:** doc 02 E9, E10; doc 03 §7, §9; doc 04 §5 to §7; doc 05 §3.8, §3.10; doc 08 PB-1 to PB-10; doc 09 §4.7. The register wins: D-04, D-05, D-20, D-31, D-42, D-44, D-46, D-62, D-63, D-94, D-116, D-117, D-143, D-144, D-183, D-197, D-198, D-199.

## Now

- **Phase:** Review finished; close waits for the pull request.
- **Next action:** open the pull request when the founder asks, CI green, the founder's own try.
- **Checks:** `make check`, then `make migrate` and `make rlscheck` on a freshly created database, passed. All Playwright journeys passed in Chromium at desktop and 360 px (114, 34 skipped by their own settings). Firefox and WebKit: not run.

## Global Constraints

- The repository is public: placeholders only in tests (`Masala Dosa`, `Asha`, `owner@example.test`).
- **Migrations 00059 and 00060**, expand-only (D-75): the release on `main` keeps working on the migrated database. 00061 is kept for a fix.
- **Lock order:** `restaurants`, review requests, `menus`, categories, dishes, and the publish lock **last**. The publish lock is `pg_advisory_xact_lock` on `publish:{restaurant}`. `livemenu.Hook.Changed` takes it, and it is the last call of a transaction. Dish rows are locked `FOR NO KEY UPDATE`: an order line's foreign key reads them, so `FOR UPDATE` makes table orders wait, or deadlock.
- **Never write a pointer to the live version on `restaurants`:** every Save holds that row `FOR SHARE`, and two Saves that both want to write it deadlock.
- **Only the worker** writes `public_menus`, `public_snapshots` and files under `media/published/`.
- **`app_platform` bypasses row-level security**, so every query the renderer runs names `restaurant_id`.
- **The public answer** is built field by field from a type of its own and checked against its schema before it is stored. It never holds a draft, an unconfirmed diet or allergen detail (D-117), the source of a photo (D-119), a file or person ID, or an internal reason.
- **A failed render leaves the last live menu as it is** (PB-4).
- Every endpoint: a route rule, `openapi.yaml` (tags `publishing`, `public-menu`, `subscriptions`), `openapitest.Check`, an isolation test and a permission test for each role that must be refused. Every event has a closed schema and a line in doc 09.
- Every new text exists in English, Kannada, Hindi and Tamil (D-139), emails included. Every view has loading, empty and error states, and an axe run at 360 px and desktop in the task that builds it.
- Dates shown to a person and the 05:00 rule use India time. Code takes `now` as an argument.
- No price and no plan name anywhere (D-39, D-138). No change to `release.yml`, `deploy.yml` or `infra/`. No AWS command, no deploy.

## Review Focus

1. **Two people save different dishes at the same moment:** both changes are live, in two versions, without an error. Test: Task 1 `TestTwoSavesAtOnce`.
2. **The menu goes back to a version whose dish was deleted, whose category was renamed and whose photo was replaced:** all three return, and today's price, sold-out mark and hidden dish stay. Test: Task 6 `TestRestoreKeepsToday`.
3. **A picture cannot be copied while a Save goes live:** the old menu stays, the team sees that the change is not live, and the retry finishes it. Tests: Task 2 `TestFailedRenderKeepsTheLiveMenu`, Task 4 `TestBehindAfterAFailedRender`.
4. **Menuly pauses the menu, then the trial ends, then Menuly resumes:** the menu stays paused for the trial, and the Owner is not told that it is back. Tests: Task 7 `TestResumeDoesNotOutliveTheTrial`, Task 8 `TestResumeNotice`.
5. **The worker was down on the reminder's day:** a reminder that is late is sent once with the true date; one that a later one replaces is skipped. Test: Task 8 `TestLateReminders`.

---

## Design notes

### Decided by the founder (2026-12-29)

| Point | Answer |
| --- | --- |
| Going back to an earlier version (D-197) | The public menu and the restaurant's dashboard both go back. Today's prices, sold-out marks and hidden dishes stay. A dish added since leaves the menu, a deleted one returns. Nothing is lost: the team can return to the newer version the same way |
| Menuly pauses a menu (D-198) | Diners see the paused page and cannot order by phone. The restaurant can still correct its menu; staff still enter orders by hand and finish open tables. Only Menuly switches it back on. The Owner gets an email both times |
| Reminder days (D-199) | 7, 3 and 1 day before the trial ends; when the menu pauses; 7 days before the restaurant loses its dashboard. For a subscription that ran out: when the 7 extra days start, and the day before the pause |
| Channel (D-199) | WhatsApp and email. This task builds the days, the texts and the email; Phone login adds WhatsApp to the same reminders |

### Approaches considered

- *Storing versions:* (a) a full copy of every dish row at each Save, as doc 05 draws it: about 1,000 rows per Save for a large menu; (b) one document per version: small, but the database no longer checks what it points to; (c) rows that are valid from one version to another, so a Save writes only what it changed. **(c):** "the current menu plus this change" (D-116) becomes literal, and the list of what changed comes with it.
- *Making a change live:* (a) build the public menu inside the Save; (b) a job per change. **(b):** a slow or broken picture copy never blocks a Save. The job exists only if the Save commits.
- *Joining changes that come close together:* (a) one waiting job per restaurant with a 5-second delay, as doc 03 draws it; (b) one job per change that stops when nothing is new. **(b):** a change that commits while a job runs is never lost, and there is no delay.
- *Going back:* (a) point back at old rows; (b) store the old content as new approved versions on the restaurant's recorded request, then publish. **(b):** approved versions stay unchangeable, and the approval history says who asked.

### Calls made in this plan

1. **On a live menu, "approved" and "live" are the same.** Each Save approves and publishes in one transaction. The dashboard, staff ordering and diners therefore see one menu, and ordering keeps reading what it reads today.
2. **The first publication** is the approval of the menu Menuly prepared, or the Owner's or a Manager's own Publish button. Both show the menu as diners will see it. Dishes that are not finished are left out and listed (D-42). While Menuly's menu waits for approval, Publish points there.
3. **A restaurant approved before this task has no live menu.** Its Owner or Manager presses Publish once.
4. **The trial starts when the menu is really live,** not when the button is pressed. Until then the page says "going live".
5. **Going back** covers dishes with their text, offers, details and photos, categories with their names and order, translations and branding. Prices, sold-out marks, hidden dishes, tax, languages and the address stay as they are now. An offer that is not below today's price does not show.
6. **A price that falls to or below an offer is saved,** so that a price can always be corrected during service. The offer stops showing, the person is told at once, and it shows again when the price rises.
7. **A paused restaurant whose trial or subscription ended can still finish open orders** (confirm, serve, cancel, kitchen marks, close the table, answer a call). It cannot start new ones.
8. **The team records only a date, "paid until".** That switches a paused or closed restaurant back on. Prices and plans come with Subscription plans. The same applies to a test restaurant: it pauses on day 30 unless a date is recorded.
9. **On test restaurants only,** the team can move the end of the trial, so the reminders and the pause can be tried in minutes. A real restaurant's trial has no such button (D-04).
10. **A simple public page** comes with this task, so a live menu can be opened at `{slug}.menuly.co.in`: the menu in its design, a paused page and a not-found page. It is marked `noindex`. The restaurant's QR code, the language picker, the page's weight and the final wording belong to Public menu and QR.
11. **A picture leaves the public server** a day after no live menu uses it. Going back copies it again.
12. **An Owner is emailed, not the Managers,** about the trial and the pause. The dashboard's start page shows the same dates to the Owner and Managers.

13. **Kept in other places than doc 03 draws them:** the time of the first publication stands on `public_menus`, and "paused" is read from the restaurant's status instead of from a paused copy of the menu, so a pause works at once, even while the worker is down.
14. **A diner receives English and one language**, not all of them: four languages in one answer pass the size limits of QR-4 on a menu with descriptions. The stored document and its hash keep every language.

### Data

**Migration 00059** (`publications`):

- `publications (restaurant_id, version_no int, kind, actor_user_id, change_request_id NULL, restored_from int NULL, branding_revision_id NULL, changes jsonb, created_at)`, key `(restaurant_id, version_no)`; `kind IN ('first','save','restore')`. `changes` counts and names dish and category IDs added, changed and removed, and says whether branding or translations changed. No text of the menu in it.
- `publication_items (restaurant_id, item_id, from_version, to_version NULL, revision_id, photo_version_id NULL, category_id, sort_order)`, `publication_categories (restaurant_id, category_id, from_version, to_version NULL, name_en, sort_order)`, `publication_translations (restaurant_id, translation_id, locale, subject_type, subject_key, from_version, to_version NULL)`. `to_version` is the first version without the row. Tenant foreign keys to the rows they name, except `publication_items.category_id` and `publication_translations.translation_id`: the check would lock a category or a translation that another Save holds while that Save waits for the publish lock. Rows of both are never deleted, `menu_items` already checks the category, and the translation ID is copied from its table; a partial unique index for the open row (`to_version IS NULL`) of each subject.
- `public_snapshots (id, restaurant_id, version_no, trigger, source_event_id NULL, schema_version, document jsonb, sha256, created_at)`; `trigger IN ('publish','change','restore','scheduled')`.
- `public_menus (restaurant_id PRIMARY KEY, snapshot_id NULL, version_no NULL, first_published_at NULL, checked_at NULL, failed_at NULL, failed_code NULL)`.
- `media_renditions.published_name text UNIQUE NULL`, `published_at timestamptz NULL`, `unused_since timestamptz NULL`.
- `team_changes.kind` also allows `restored` and `contacts`.
- Row-level security as in 00058. `app_tenant`: `SELECT, INSERT` on the publication tables, `UPDATE (to_version)`; `SELECT` on `public_menus`. `app_platform`: `SELECT` on what the renderer reads (`photo_versions` and `branding_revisions` included, which it cannot read today), `ALL` on `public_menus` and `public_snapshots`, `UPDATE` of the three rendition columns. `app_public`: `SELECT (restaurant_id, snapshot_id)` on `public_menus` and `SELECT (id, restaurant_id, sha256, document)` on `public_snapshots`, whose policy shows only the row its restaurant points to. `app_diner`: nothing.

**Migration 00060** (`subscriptions`):

- `restaurants.menuly_paused_at timestamptz NULL`.
- `subscriptions (restaurant_id PRIMARY KEY, state, trial_starts_at, trial_ends_at, paid_until date NULL, pauses_at NULL, paused_at NULL, access_ends_at NULL, updated_at)`; `state IN ('trialing','trial_ended','active','grace','lapsed')`. Rows for restaurants already live start from `first_published_at`.
- `owner_notices (id, restaurant_id, kind, due_on date, event_on date, created_at, emailed_at NULL, skipped_at NULL)`, unique `(restaurant_id, kind, event_on)`. Phone login adds its WhatsApp column.
- **Who may write.** `app_tenant` still cannot update a restaurant's `status` or `dashboard_access` (`TestTenantCannotUpdateStatus` stays as it is), nor `subscriptions`: it has `SELECT` there, and `SELECT, INSERT` on `owner_notices`. The team's actions go through one function, `set_restaurant_standing(…)`, `SECURITY DEFINER` with a fixed `search_path` as in 00008. It writes `restaurants` (status, access and its reason, `menuly_paused_at`, churn columns) and `subscriptions`, only for `app_current_restaurant()`, and only when the transaction's user is an active Platform Owner or Menuly Admin; otherwise it raises. The worker writes the same columns as `app_platform`. `app_public`, `app_diner`: nothing.

### Two facts, one rule

A menu is paused when Menuly paused it **or** when the trial or subscription ended. `billing.Settle` works out the restaurant's status and dashboard access from the stored facts, and is the only code that writes them after the first publication:

| Facts | Status | Dashboard |
| --- | --- | --- |
| Live, trial running or paid | `active` | full |
| Paused by Menuly only | `paused` | full |
| Trial ended, or 7 extra days over | `paused` | read-only for 30 days, then none |
| Left Menuly (`churned`) | `churned` | none |

**Times.** The trial ends 30 days after `first_published_at`. A subscription runs to the end of its `paid_until` day and has 7 more days. The pause comes at that time, or at a restaurant that takes orders at the next 05:00 India time. The reminders count from the date of that pause and are sent from 10:00.

### Routes

Restaurant, below `/api/restaurants/{rid}`:

| Method and path | Capability |
| --- | --- |
| `GET /publications/current` → `state` (`not_published`, `going_live`, `live`, `paused`), `published_at`, `behind` (a change is not live yet), `approval_waiting`, `left_out[]` (`item_id`, `name`), `left_out_photos`, `left_out_branding` | `dashboard.view` |
| `GET /publications/preview` → the menu Publish would show, with `menu_sha256` | `content.approve` |
| `POST /publications` (`menu_sha256`) → 202; 409 `already_published`, `approval_waiting`, `content_changed`; 422 `menu_empty` | `content.approve` |
| `GET /subscription` → `state`, `trial_ends_on`, `paid_until`, `pauses_on`, `access_ends_on`, `paused_by_menuly` | `billing.status.view` |

Team, below `/api/admin/restaurants/{rid}`:

| Method and path | Capability |
| --- | --- |
| `GET /publications/current`; `GET /publications?before=` (20 a page); `GET /publications/{no}/preview` | `publishing.rollback` |
| `POST /publications/{no}/restore` (`current`: the version the team saw) → 202, with the recorded request in `X-Menuly-Change-Request`; 409 `version_conflict`, `already_current`; 404 for an unknown version | `publishing.rollback` |
| `POST /menu-pause` (`reason`, 1 to 500 characters, internal) and `POST /menu-resume` → 204; 409 `not_published`, `already_paused`, `not_paused` | `menu.pause`, `menu.reactivate` |
| `GET /subscription` | `billing.records.view` |
| `PUT /subscription` (`paid_until`, `from`: the date shown) → 204; 409 `version_conflict`; 422 `date_too_early` (before today or before the trial's last day), `date_too_late` (over 400 days ahead) | `billing.records.manage` |
| `PUT /subscription/trial-end` (`ends_at`) → 204; 403 `test_restaurant_only` | `billing.records.manage` |
| `POST /churn` (`reason`) → 204; 409 `already_churned`. This and the two routes above: 409 `not_published` without a live menu | `billing.records.manage` |

Diners, on the restaurant's own host: `GET /api/public/menus/{slug}?locale=` → 200 `{"state":"live", …}` or `{"state":"paused","name":{…}}` in English plus that language (English only for `en` or a language the menu does not show), `Cache-Control: public, max-age=30` and an `ETag` that covers the language; 304; 404 `not_found` for any other slug, another restaurant's slug on this host, and a restaurant without a live menu.

### Events (doc 09)

`publication.activated` (`version_no`, `kind`, `published_by`, `restored_from`, `change_request_id`, `items_in_baseline`, `diff_counts`), `public_snapshot.rendered` (`version_no`, `trigger`, `snapshot_sha256`, `snapshot_bytes`, `public_item_count`, `build_ms`, `lag_ms`, `source_event_id`: the change that caused it, whose audit row names the person, PB-8), `public_snapshot.skipped_no_change` (`snapshot_sha256`, `source_event_id`), `publication.failed` (`version_no`, `stage`, `error_code`, `attempt`), `publication.preview_generated` (`diff_counts`, for a first publication or an earlier version), `offer.window_changed` (`item_id`, `change`), `media.renditions_released` and `media.renditions_removed` (`count`), `item.restored`, `category.restored`, `menu.paused` and `menu.resumed` (`by`: `menuly`, `trial`, `subscription`), `trial.started`, `trial.end_moved` (test only), `trial.expired`, `trial.reminder_sent`, `trial.recovery_period_ended`, `subscription.recorded` (`paid_until`), `subscription.grace_started`, `subscription.grace_ended`, `restaurant.churned`, `restaurant.reactivated`. The internal reason of a pause or churn is in the audit payload, never in a log line. Doc 09 §4.7 changes with the code: one `version_no` replaces `publication_id` and `snapshot_no`, one source event replaces the list, and the approval age goes, because a Save approves and publishes at once.

### Screens

| Screen | Where | Shows |
| --- | --- | --- |
| Publish | `/r/:rid/publish`, linked from the start page until the menu is live | The menu as diners see it, what is left out, one Publish button |
| Start page | existing | One line for the menu's state, one for the trial or subscription |
| Approve the menu | existing | The button becomes "Approve and publish"; then "going live" and the link |
| Menu versions | admin, restaurant page | The list, each version's preview, "Go back to this version" |
| Pause and subscription | admin, restaurant page | Pause or resume; paid until; left Menuly; trial end on a test restaurant |
| Public menu | `{slug}.…/` | The menu, "paused", or "not found" |

```
Publish your menu                         Menu versions (Menuly team)
[ the menu as diners see it ]             7  today 14:10  Asha   1 dish changed        live
Not on the menu yet: 2 dishes             6  today 13:02  Asha   photo changed   See · Go back
  Filter Coffee · Vada                    5  yesterday    Menuly (on request)    See · Go back
[ Publish ]
```

---

## File structure

| Path | Holds |
| --- | --- |
| `services/api/migrations/00059_publications.sql`, `00060_subscriptions.sql` | The tables above |
| `services/api/internal/livemenu/livemenu.go` | `Change`, `Hook`: what the writing packages call. It imports none of them |
| `services/api/internal/publishing/` | `versions.go` (sync, list), `read.go` (a version as a menu), `document.go` + `document.schema.json` (public answer), `render_job.go`, `pictures.go`, `due_job.go`, `first.go`, `restore.go`, `handlers.go`, `queries.sql` |
| `services/api/internal/publicmenu/` | The public endpoint, on the `app_public` pool only |
| `services/api/internal/billing/` | `settle.go` (the rule, no database), `subscription.go`, `tick_job.go`, `handlers.go`, `queries.sql` |
| `services/api/internal/notify/owner_notice_job.go`, `templates/owner_notice.*` | The reminder emails |
| `services/api/internal/content/restore.go`, `internal/translation/restore.go`, `internal/branding/restore.go` | Old content stored again as a new approved version |
| `packages/publishing/src/` | `PublishScreen`, `MenuState`, `VersionsSection`, `PauseSection`, `SubscriptionSection`, `publishingApi.ts` |
| `packages/menu-render/src/fromDocument.ts` | The public answer as a `MenuView` |
| `apps/public-menu/src/` | `MenuPage`, `PausedPage`, `NotFoundPage` |

---

## Tasks

### Task 1: Versions of the live menu

**Model:** Sonnet 5.6, `high`. **Files:** `00059_publications.sql`, `internal/livemenu`, `internal/publishing/{versions.go,queries.sql}`, `internal/catalog/rls_test.go` pattern for the new tables, doc 05 §3.8.

**Produces:**
```go
package livemenu
type Change struct { Kind string; Actor teamchange.Actor; Request *uuid.UUID; RestoredFrom int32; EventID uuid.UUID } // Kind: "first","save","restore","fast"
type Hook interface { Changed(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c Change, now time.Time) error }

package publishing
type Service struct { Pool *pgxpool.Pool; Queue *river.Client[pgx.Tx]; Now func() time.Time }
func (s *Service) Changed(...) error                                     // livemenu.Hook
func Sync(ctx context.Context, tx pgx.Tx, rid uuid.UUID, c livemenu.Change, now time.Time) (version int32, changed bool, err error)
func Drift(ctx context.Context, tx pgx.Tx, rid uuid.UUID) ([]string, error) // subjects where approved and live differ; for tests
```

`Sync` takes the publish lock, compares the approved state (dishes not archived with `approved_revision_id`, `approved_photo_version_id`, category and order; categories not archived; `approved_branding_revision_id`; `translation.Publishable`) with the open rows, closes and inserts what differs, and writes one `publications` row only when something differs. `Changed` does nothing at a restaurant without a version unless `Kind` is `first`. `fast` (price, sold out, hidden, tax, address) only queues a render and never runs `Sync`, so it can never publish content (D-63). The others run `Sync` and queue a render. `Drift` leaves out the names of price labels: a label that comes back shows English until the next Save. A gap left by an older release that was switched back to (D-75) closes with the next Save.

- [x] Failing tests: `TestFirstVersionHoldsApprovedOnly` (a draft and an archived dish have no row); `TestSaveWritesOnlyWhatChanged` (300 dishes, one new revision: exactly one row closed, one inserted, `changes.items_changed` holds the one ID); `TestPriceWritesNoVersion`; `TestPricePublishesNoContent` (an approved revision that is not in the live version, then a Staff price: the text of the dish stays, PB-9); `TestTwoSavesAtOnce` (two transactions, two dishes: versions 2 and 3, `Drift` empty; the same for a dish Save beside a new dish in its category, and beside a rename of that category); `TestVersionReadsAsItWas` (rows of version 1 after three changes equal the first ones); `TestChangedBeforeFirstPublicationDoesNothing`; isolation and grants of each role; `TestTenantCannotRewriteAVersion` (only `to_version` once, from NULL).
- [x] Migration, `make migrate`, `make rlscheck`, `sqlc`, code; the tests pass. Commit, push.

### Task 2: From a version to the public answer

**Model:** Sonnet 5.6, `high`. **Files:** `publishing/{read.go,document.go,document.schema.json,render_job.go,pictures.go}`, `content/preview.go` (split), `platform/config` (`MediaDir`, `MENULY_MEDIA_DIR`, default `/var/lib/menuly/media` in production and `.local/media` elsewhere, git-ignored), `cmd/menuly/main.go`, docs 03 §7, §9 and 05 §8.

**Consumes:** Task 1. **Produces:**
```go
package content
func PreviewOf(ctx context.Context, tx pgx.Tx, rid uuid.UUID, m MenuForApproval, now time.Time) (Preview, error) // MenuPreview calls it

package publishing
func ReadVersion(ctx context.Context, tx pgx.Tx, rid uuid.UUID, version int32) (content.MenuForApproval, error) // that version, today's prices, marks, tax and languages
func Build(p content.Preview, pictures map[uuid.UUID]Picture) (Document, error)                                  // the allow-list, then the schema
type Picture struct { Name string; Widths []int; Width, Height int } // files {Name}-{width}.webp and .jpg under /media/
type RenderArgs struct { RestaurantID uuid.UUID `json:"restaurant_id"`; Trigger string `json:"trigger"`; EventID uuid.UUID `json:"event_id"` } // kind publishing.render
```

The job, in order: read the newest version and copy its missing pictures (S3 first, then the disk through a temporary file and a rename, mode 0644); take a render lock of its own for the restaurant; read the newest version again and start over if it moved; build from that number with the prices and marks of now; when the hash equals the live one, only set `checked_at` and `version_no`; otherwise store the snapshot and point `public_menus` at it. Both clear `failed_*` and set `checked_at` to the `now` the answer was built with. The first snapshot also sets `first_published_at` and the status `active`. `Name` is the first 32 hex characters of SHA-256 over the asset's ID and the file's bytes, so it can neither be guessed nor link two restaurants. Each failed attempt records `publication.failed`; the last of 6 also sets `failed_at` and `failed_code`, if need be in a row without a snapshot. `publishing.due` (Task 5) then tries again every 15 minutes.

- [x] Failing tests: `TestDocumentHoldsOnlyAllowedFields` (golden file; an extra field fails the schema); `TestUnconfirmedDietIsNotProvided`; `TestHiddenAndDraftNeverAppear` (with a waiting revision and photo, after a price change); `TestRenderHoldsOnlyItsRestaurant` (two restaurants, worker pool); `TestSameContentKeepsTheSnapshot`; `TestFailedRenderKeepsTheLiveMenu` (storage error, then a schema error: the pointer stays, then a retry succeeds); `TestLateChangeIsNotLost` (a change commits while a render runs); `TestFirstRenderStartsOnce` (`first_published_at` never changes again); `TestPicturesAreCopiedBeforeTheyShow` (also when a new photo commits between the copy and the lock); `TestDocumentSize` (of a menu with 4 languages, each language's answer at most 120 KB gzip for 300 dishes and 60 KB for 150: QR-4).
- [x] Code; the preview tests of Branding still pass unchanged. Commit, push.

### Task 3: The public menu opens in a browser

**Model:** Sonnet 5.6, `medium`. **Files:** `internal/publicmenu`, `authz/{routes.go,diner.go}`, `httpserver/server.go`, `cmd/menuly` (pool `app_public`), `openapi.yaml`, `packages/menu-render/src/fromDocument.ts`, `apps/public-menu/src`, `dev/Caddyfile`, `dev/trial/Caddyfile` (`/media/*` from `MENULY_MEDIA_DIR`, immutable, `nosniff`).

**Consumes:** `Document`, `Picture`. **Produces:** the access rule `authz.PublicMenu` for the table of restaurant hosts, beside `Diner`: only `GET`, host slug equal to the path's slug, the `app_public` pool only, no restaurant filter and no `no-store`; the handler decides by status. The `Diner` rule stays as it is (test restaurants that are open); `fromDocument(doc: PublicMenu): MenuView`; the page `/`.

- [x] Failing Go tests: `TestPublicMenuOfARealRestaurant` (not of the kind test: 200, while its ordering routes stay 404); `TestPublicMenuOfItsOwnHostOnly` (another slug, a retired slug, no live menu: the same 404); `TestPublicMenuETag` (304, and a new tag after a price); `TestPausedAnswerHasNoMenu`; `TestPublicPoolCannotReadAnythingElse` (an older snapshot, revisions, `publications`: refused).
- [x] Failing page tests: draws a live menu; paused; not found; a failed read offers "Try again"; in English until the language picker comes; pictures use WebP with JPEG as fallback, and only the first ones load at once.
- [x] Texts: "This menu is not available right now." / "Please ask the staff for the menu."; "There is no menu at this address."; "The menu did not load." / "Try again". `noindex` on all three. Commit, push.

### Task 4: The first publication

**Model:** Sonnet 5.6, `high`. **Files:** `publishing/{first.go,handlers.go}`, `content/{onboarding.go,onboarding_handlers.go}`, `teamchange/gate.go` (comment only: the rule stays `onboarding_approved_at`, which both ways to publish set), doc 04 §5, doc 03 §7.

**Consumes:** `Sync`, `content.EndOnboarding` (new, from `ApproveOnboarding`), `content.MenuHash`. **Produces:** `content.ApprovedMenu(ctx, tx, rid) (MenuForApproval, error)`, approved content only, used by the preview, its hash and `First`; the parameter `live livemenu.Hook` of `content.ApproveOnboarding`, which calls it with `Kind: "first"` (`content` cannot import `publishing`), and its wiring in `httpserver/server.go`; the restaurant's three `/publications` routes; `publishing.First(ctx, tx, rid, actor, menuSHA256, now) error`; `publishing.CurrentOf(ctx, tx, rid) (Current, error)`.

- [x] Failing tests: `TestApprovalPublishes` (approve: version 1, one render job, onboarding ended); `TestPublishOwnMenu` (Owner and Manager; Staff 403); `TestPublishRefusals` (each code of the route table); `TestPublishLeavesDraftsOut` (listed in `left_out`, not in the version); `TestApprovedEarlierCanPublish` (`onboarding_approved_at` set, no version); `TestPublishTwiceAtOnce` (one version, one 409); `TestTeamCannotPublish`; `TestGateAfterPublish` (the team needs a request from the first publication on).
When an Owner or Manager publishes their own menu, photos and branding of the team that still wait are set aside, as an approval does, because nobody could approve them afterwards. The page says so before the button. Text drafts stay drafts.

- [x] More failing tests: `TestPreviewIsWhatGoesLive` (with a draft, a waiting photo and waiting branding: the preview equals the first public answer); `TestBehindAfterAFailedRender` (`behind` is true, `going_live` before the first menu).
- [x] Remove the job kind `notify.review_email`, which only ends jobs of an old release. Commit, push.

### Task 5: Every change goes live

**Model:** Sonnet 5.6, `high`. **Files:** the writers below, `publishing/due_job.go`, `httpserver/server.go`, `catalog/fastupdate.go`, `menu-editor` (`QuickScreen.tsx`, `ItemForm.tsx`), docs 04 §5, 09.

**Consumes:** `livemenu.Hook`. Each remaining service gets a `Live livemenu.Hook` field that must not be nil: `catalog.Service.change` (every dish, category, price, mark, tax and diet write), `content` (review decisions), `translation` (handlers, `Confirm`, approvals), `branding.Service.Save`, `photos.Service`, `menuimport` apply, `tenancy` (languages and address).

`publishing.due`, every minute, queues a render for each live menu with an offer that starts or ends between `checked_at` and now, or with a word of Menuly's lists approved since `checked_at` (less a minute, for an approval that commits after a render has read the words); and every 15 minutes for each restaurant whose last render failed or whose newest version is not live after 10 minutes. Daily at 03:45: it removes published pictures that no live menu has used for 24 hours, and snapshots over 90 days old that are neither live nor the last of their version.

- [x] Failing tests: `TestEveryWriterPublishes` (a table with one case per restaurant and team route that changes the menu: afterwards `Drift` is empty and one render job waits; the test walks the route table and fails on an unsafe menu route without a case); `TestRefusedChangeQueuesNothing`; `TestHideByTheTeamNeedsNoRequest`; `TestOfferStartsAndEnds`; `TestApprovedWordReachesLiveMenus`; `TestFailedMenuIsTriedAgain` (first publication and later change); `TestPriceAtOrBelowOffer` (saved; `offers_off` holds the dish; the public answer has no offer; it returns when the price rises); `TestUnusedPictureLeavesAfterADay`, `TestPictureOfAnotherMenuStays`; `TestOldSnapshotsGo`.
- [x] The `in_published_baseline` of the price and mark events tells the truth.
- [x] Texts: after a Save on a live menu "Saved. Diners see it within a minute."; "The offer on {dish} is hidden: it is not below the new price." Commit, push.

### Task 6: Going back to an earlier version

**Model:** Sonnet 5.6, `high`. **Files:** `publishing/restore.go`, `content/restore.go`, `translation/restore.go`, `branding/restore.go`, `catalog` (restore of a dish and a category), `photos` (a version's picture in the preview), docs 04 §5, 05.

**Consumes:** `ReadVersion`, `teamchange.Gate`, `Sync`. **Produces:** `func (s *Service) Restore(ctx context.Context, rid uuid.UUID, a teamchange.Actor, to, seen int32) error`; the team's version routes.

One transaction, on the recorded request, in this order: lock the restaurant, the open requests, the menu, its categories and dishes; archive the dishes that are live now and not in the version, then the categories that are not in it and hold no dish any more (as `ArchiveItem` does, open requests included); bring back archived categories and dishes of the version; store what differs as a new approved revision, photo version and branding version, approved on the request; set names, categories and order; restore the translations; `Changed` with `Kind: "restore"`; tell the Owner (`restored`).

Rules: content that already equals the version's gets no new row. A diet or allergen confirmation is copied with its person and time, because the restaurant confirmed exactly these details (D-117). For each language on the menu: the version's translation, else the newest one ever approved for exactly this English, else English. A dish that was never live stays as it is, and so do the open drafts of dishes that do not change. A dish whose content changes may hold one open draft at most, and offers and pairs can be written on a draft only: so its open draft and requests are set aside first, then the new version is created as a draft, filled and approved.

- [x] Failing tests: `TestRestoreKeepsToday` (a dish added since is gone, a deleted one is back, a renamed category and a replaced photo are back; price, sold-out mark, hidden dish, tax and languages are today's); `TestRestoreAndReturn` (from 5 to 2, then to 5: the content of 5 again, versions 6 and 7); `TestRestoreNeedsARequest`; `TestRestoreRefusals`; `TestRestoreRollsBackWhole` (an error at the last step changes nothing); `TestRestoreKeepsConfirmations`; `TestRestoreOverAnOpenDraft` (on a dish that changes, with offers and pairs, and on one that does not); `TestRestoreChoosesTranslations`; `TestRestoreRacesASave` (one of them gets 409 or waits, `Drift` empty); the restaurant's own dashboard cannot reach the routes. Commit, push.

### Task 7: Pausing, and what a paused restaurant may do

**Model:** Sonnet 5.6, `high`. **Files:** `00060_subscriptions.sql`, `internal/billing/{settle.go,subscription.go,handlers.go,queries.sql}`, `authz/{routes.go,access.go}`, `ordering` route rules, `identity` (ending sessions), docs 03 §5, §6, 04 §6, 05 §3.10.

**Produces:**
```go
package billing
type Facts struct { FirstPublishedAt, TrialEndsAt time.Time; PaidUntil *time.Time; TakesOrders bool; PausedAt, MenulyPausedAt, PlannedAt, ChurnedAt *time.Time }
type Standing struct { Status, Access, AccessReason, State string; PausesAt, PausedAt, AccessEndsAt *time.Time }
func Work(f Facts, now time.Time) Standing                                    // the rule, no database
func Settle(ctx context.Context, tx pgx.Tx, rid uuid.UUID, now time.Time) (before, after Standing, err error)
func Start(ctx context.Context, tx pgx.Tx, rid uuid.UUID, publishedAt time.Time) error // called by the first render

package authz
type Rule struct { /* … */ WhileReadOnly bool } // allowed for a read-only restaurant
```

`WhileReadOnly` is set on exactly: confirm, serve and undo, cancel a dish, kitchen mark and seen, close a table, answer a waiter call. When access becomes none, the sessions of members who belong to no other open restaurant end; the login already shows the notice.

- [x] Failing tests: `TestWork` (a table: trial day 29, 30 and 60; 05:00 with and without orders, also when the trial ends at 04:59 and 05:00; paid; extra day 7 and 8; paused by Menuly before and after the trial's end; churned; a payment recorded in each state); `TestResumeDoesNotOutliveTheTrial`; `TestPauseByMenulyKeepsTheDashboardOpen` (menu edit and an order by hand work; a guest's phone is refused; the public answer is `paused` at once); `TestReadOnlyRoutes` (the exact list; everything else that writes gives 403 `restaurant_read_only`); `TestPaidUntilReopens` (from read-only, from closed, from churned); `TestTrialEndOnlyForTest`; `TestStandingFunctionRefuses` (an Owner's transaction, another restaurant, a disabled team member); `TestNeverPublished` (pause, date, trial end and churn give 409 `not_published`); `TestSessionsEndWithAccess` (a member of a second restaurant stays signed in); roles of each route. Commit, push.

### Task 8: The trial runs by itself, and the Owner is told

**Model:** Sonnet 5.6, `high`. **Files:** `billing/tick_job.go`, `notify/owner_notice_job.go`, `notify/templates/owner_notice.{en,kn,hi,ta}.txt`, `cmd/menuly/main.go`, docs 03 §9, 09.

**Produces:** `func Tick(ctx context.Context, pool *pgxpool.Pool, now time.Time) error`, every 5 minutes: settles every restaurant whose next time has come, and from 10:00 India time writes the due reminders to `owner_notices`. The job `notify.owner_notice {restaurant_id, notice_id}` sends one email in the Owner's language and sets `emailed_at`. Pausing and resuming by Menuly write a notice in their own transaction.

| Kind | Subject | Text |
| --- | --- | --- |
| `trial_7`, `trial_3`, `trial_1` | Your menu pauses on {date} | Your free trial is over by then. To keep the menu online, tell Menuly before that day. |
| `trial_paused` | Your menu is paused | Your free trial has ended. Diners see that the menu is not available. Everything you entered is kept, and you can look at it until {last full day}. Tell Menuly to switch it on again. |
| `grace_started` | Your subscription has ended | Your menu stays online until {last full day}. |
| `grace_last` | Your menu pauses tomorrow | Your subscription ended on {date}. |
| `lapse_paused` | Your menu is paused | Your subscription has ended. The rest as `trial_paused`. |
| `access_7` | Your dashboard closes on {date} | Your menu is paused. From that day you can no longer sign in to this restaurant. Your data is kept, and Menuly can switch everything on again. |
| `menuly_paused` | Menuly has paused your menu | Diners see that the menu is not available. You can still correct your menu and take orders by hand. Menuly switches it on again. |
| `menuly_resumed` | Your menu is online again | Diners can open it now. |

The menu, or the dashboard, ends early on the day a notice is about (00:00, 05:00 or the hour of the first publication), so "until" names the day before: the last full day. While Menuly's pause is on, the reminders of a coming end keep their days and read so, chosen when the email is sent:

| Kind | Subject | Text |
| --- | --- | --- |
| `trial_7`, `trial_3`, `trial_1` | Your free trial ends on {date} | Menuly has paused your menu at the moment. When the trial is over, nothing can be changed any more. To go on, tell Menuly before that day. |
| `grace_started` | Your subscription has ended | Menuly has paused your menu at the moment. You can change it until {last full day}. |
| `grace_last` | From tomorrow your menu cannot be changed | Your subscription ended on {date}. To go on, tell Menuly. |

In these trial reminders {date} is the day of the pause, as in the normal text, so that the last one arrives the day before. Where the trial or subscription paused the menu already, Menuly's pause tells nothing; if that pause is then lifted (a payment, a moved trial end) and Menuly's stays, the Owner is told then, unless an email of this pause went already. Of several unsent notices of Menuly's pause, or of its end, only the newest is sent.

- [x] Failing tests: `TestReminderDays` (each kind on its day, from 10:00, once); `TestLateReminders` (a worker silent from day 7 to day 2: one reminder, with the true date); `TestPaymentStopsReminders`; `TestPauseAtFive`; `TestTickTwiceIsQuiet` (also two workers at once); `TestNoticeWithoutAnOwner`; `TestResumeNotice` (a resume writes `menuly_resumed`, one after the trial's end does not); `TestFailedEmailIsRetried`; each kind in four languages with its date, no unfilled placeholder. Commit, push.

### Task 9: Screens

**Model:** Sonnet 5.6, `medium`. **Files:** `packages/publishing`, `apps/restaurant-dashboard` (`RestaurantHome`, routes), `apps/admin-dashboard/src/restaurants`, `packages/approvals/src/MenuApproval.tsx`, `packages/i18n/src/*/publishing.ts`.

**Consumes:** the routes above, `PreviewFrame`, `useChangeRequest`.

- [x] Failing tests: Publish shows the menu before the button is active, lists what is left out, sends the hash it showed and says so when the menu changed meanwhile; "going live" turns into the link without a reload, and into "It is taking longer than usual. Your menu is saved, and we keep trying." after 2 minutes; the start page shows each state and date (Staff see no trial date); the versions list says who, when and what, shows a preview and asks once more before going back, with the request recorded; pause asks for a reason; the paid-until date is confirmed in words; the trial-end field shows only on a test restaurant; every form keeps its input after an error; read-only restaurants show no active Save on the menu, quick, approval, translation, photo and branding screens (left by Login and roles, and Approvals).
- [x] Texts: "Publish"; "Diners see your menu as soon as you publish it."; "Your menu is live."; "Your menu is going live. This takes a few seconds."; "Menuly has paused your menu. You can still change it."; "Your trial ends on {date}."; "Your menu is paused, and nothing can be changed. Tell Menuly to switch it on again."; "Go back to this version?" / "The menu and the dashboard go back to {date}. Today's prices, sold-out marks and hidden dishes stay."
- [x] Axe at 360 px and desktop for each new screen. Commit, push.

### Task 10: Journeys and documents

**Model:** Sonnet 5.6, `medium`. **Files:** `e2e/journeys/publishing.spec.ts`, `e2e/lib`, the journeys the task changes, docs 00, 02 to 06, 08, 09, `infra/README.md` (text only, where it differs), `docs/STATUS.md`.

- [x] `publishing.spec.ts`: approve the prepared menu as the Owner and open it as a diner; change a dish as the Owner and a price as Staff, both visible within a minute; hide a dish as Menuly; go back to version 1 and see the diner's and the restaurant's menu; pause and resume, with both emails read; move a test restaurant's trial end, read the reminder, see the pause and the read-only dashboard, record a date and see it live. Axe on the public page.
- [x] Run again: `onboarding-approval`, `one-save`, `quick-update`, `branding`, `photos`, `translations`, `menu-import`, `table-pin`, `live-orders`, `kitchen`, `languages-layout`, `slug-change`, `menu-designs`.
- [x] The documents describe what is built. Build-phase end: `make check`, `make migrate`, `make rlscheck`. Commit, push.

---

## Exit check

- A real browser shows a test restaurant's menu at its own address after the Owner's approval, and after an Owner's own Publish.
- A Save by the Owner and a price by Staff reach the open address within a minute (PB-6); nothing unapproved, unconfirmed or hidden appears (PB-1, PB-9, PB-10); a failed render leaves the last menu (PB-4); going back takes under 5 minutes (PB-5).
- Pause, resume, the reminders, the automatic pause at day 30 and at 05:00, the closing of the dashboard and the way back all work on a test restaurant.
- The founder tries it: approve the test restaurant's menu as the Owner, change a dish and, as Staff, a price, and see both change.

**Left for later tasks:**

- **Public menu and QR:** the QR code, the language picker, indexing, share, footer and privacy link, a page with content before the script runs, the final look of the paused and not-found pages.
- **Phone login:** sends `owner_notices` on WhatsApp too, once Meta approves the texts.
- **Monitoring:** the hourly price probe and the daily comparison of live menus (`Drift`); an alarm for `publication.failed`.
- **Bills and payments:** adds its routes for finishing an open bill to `WhileReadOnly` (D-04).
- **Subscription plans:** plan and price beside `paid_until`.
- **Ordering on the diner's phone:** reads the same approved content; a live restaurant that is not a test one opens there.

## Evidence

**Task 1, versions of the live menu:**

- The new tests failed against empty stubs, then passed. All Go packages passed with `-race` on the local stack, with `make go-lint`, `make sqlc-check`, `make migrate` and `make rlscheck`. Front-end checks: not run (no front-end change).
- With a foreign key added for the category of a dish row, a Save beside a rename and beside a new dish hung on the publish lock; without it they pass, so the key stays out.
- `TestPhotoTablesGrants` now expects the worker to read photo versions, as the new grant says; it still refuses every write.
- After review: a Save beside a reworded price label that came back hung on the translation's foreign key, so that key is gone; the publishing, migration, lint, sqlc and row-level security checks passed again.

**Task 2, from a version to the public answer:**

- The new tests failed against empty stubs, then passed with a real bucket, none skipped. All Go packages passed with `make go-lint` and `make sqlc-check`. Front-end checks and `make rlscheck`: not run (no front-end change, no migration change).
- Size of the answer a diner receives (compact JSON, gzip level 6; four languages, the seeded vocabulary, full branding, a tenth of the descriptions near the limit and the rest 14 words): at most 45,404 bytes for 150 dishes (limit 61,440) and 88,336 for 300 (limit 122,880) in any one language. The stored document with all four is 76,701 and 149,261 bytes.

**Task 3, the public menu in a browser:**

- The Go endpoint tests and the page tests failed before the code, then passed (the grant test passed at once: the grants of migration 00059 were enough, so no migration changed). Go tests of the changed packages, `make go-lint`, `make sqlc-check` and `pnpm check` passed.
- Opened in Chromium at 360 px and desktop behind `dev/Caddyfile` with made-up snapshots and pictures: both designs, a dish page, paused, not found and a failed read. axe found nothing and nothing scrolls sideways.
- First-load JavaScript of the public-menu app, gzipped: 68 KB before, 82 KB with a design (limit 120 KB).
- Not run: the Playwright journeys (no Mailpit on this machine) and the trial containers.

**Task 4, the first publication:**

- The new API tests failed before the code (no version, no routes), then passed; with the restaurant lock taken out, two Publishes at once both succeeded, so the test holds it. All Go packages, `make go-lint` and `pnpm check` passed; `make rlscheck`: not run (no migration change).
- All journeys passed in Chromium (110, 34 skipped by their own settings); the reset between journeys now clears the publication tables. Firefox and WebKit: not run.
- `TestPublicMenuOfItsOwnHostOnly` (Task 3) also failed without this change, by the order of a Go map; its last step now sets what it needs.
- `publishing.First` is a method of `publishing.Service`, which holds the job queue.
- After review: a menu a diner would see empty is refused by Publish, send and approval; new tests failed first, and the checks above and the onboarding-approval journey passed again.

**Task 5, every change goes live:**

- The writer, price and due-job tests and the screen tests fail without the code (the due job's were shown to fail by switching it off), and pass with it. All Go packages passed with `-race`, with `make go-lint` and `make sqlc-check`; `pnpm check` passed; the one-save and quick-update journeys passed in Chromium at both widths. `make rlscheck`: not run (no migration change).
- `TestEveryWriterPublishes` walks the route table, so a new route that changes something needs a case or a reason.
- The menu read gives the live menu's state in the words of the publications read; a Save on a paused restaurant says that diners see it when the menu is back.
- After review: a word approved as a menu was checked, a cleanup beside a copy of the same picture, a scheduled render of a broken menu, a Save that changes nothing and an offer on a removed price each got a failing test first. Copies of a picture share its lock and only a removal holds it alone, so two renders never wait for each other. The publishing, catalog, content and translation tests, `make go-lint`, `make sqlc-check` and `pnpm check` passed.

**Task 6, going back to an earlier version:**

- The new tests failed first (no such method or route; a scheduled render had one attempt; no notice or email text), then passed, the restore tests also with `-race`. All Go packages, `make go-lint`, `make sqlc-check` and `pnpm check` passed. No migration. Playwright: not run (the screens are Task 9).
- Approved branding cannot be taken off a restaurant (database rule), so a version without branding comes back as the plain design under today's name.
- The preview draws old pictures through the admin app's existing picture routes, which serve any version of that restaurant's photos; no new route.
- The test that walks the team's routes for the recorded request lists the restore as held by the publishing tests, as it needs a published menu.
- A two-dish order beside a held restore waited for it (failing test first), and goes through now that dish rows are locked `FOR NO KEY UPDATE`.
- Measured: 300 dishes changed with text, photo and translations: 5.6 s, 13,576 statements. The server's write timeout is 30 s and the production instance is small, so the restore route has 3 minutes to answer. No request context deadline exists.
- The preview of a version takes its translations and its plain design by the same code as the restore; tests compare its translated texts with the public answer after the restore.

**Task 7, pausing:**

- The new tests failed first (no rule, no routes, no standing), then passed; the two lock tests also fail when the row lock is made stronger or removed. All Go packages, `make go-lint`, `make sqlc-check`, `make migrate` (00060), `make rlscheck`, `make secrets-scan` and `pnpm check` passed. Playwright: not run.
- `billing.Settle` itself records `menu.paused` and `menu.resumed` with `by` `trial` or `subscription`, so the timed job does not record them again. `trial.expired`, `trial.recovery_period_ended` and `subscription.grace_*` are not recorded yet: they belong with the timed job.
- A backfilled restaurant's pause time is its trial end; the 05:00 rule applies from its next settle. Switching table orders on or off does not settle.
- The reset of the Playwright database also clears subscriptions, notices and the standing columns.

**Task 8, the trial runs by itself:**

- The new tests failed against empty stubs (no notice, no email, no pause), then passed. All Go packages (billing, notify, audit, identity, migrations and the commands with `-race`), `make go-lint`, `make sqlc-check`, a fresh `make migrate`, `make rlscheck` and `make secrets-scan` passed; the worker starts and stops cleanly. `pnpm check` (no front-end change; prettier passed on the documents) and Playwright: not run.
- Migration 00060 changed: the one-notice-per-day rule leaves out Menuly's pause and resume, which are told each time.
- `trial.expired` and `subscription.grace_ended` are recorded when the pause takes effect, in the same change as `menu.paused`. A restaurant has at most one active Owner, so each notice is one email.
- After review (a fix round): Menuly's pause has its own reminder texts, "until" names the last full day, only the newest notice of a pause or resume is sent, a reminder whose date moved back is written again, the later of the paid time and a moved trial end gives the cause, and the job logs each failed restaurant. The new and corrected tests failed first; billing, notify, audit, migrations and the commands pass with `-race`, with `make go-lint`, `make sqlc-check` and `make secrets-scan`.

**Task 9, screens:**

- The Go tests for the removed-price reason failed first, then passed with the publishing, catalog and content tests; `make go-lint`, `make sqlc-check`, `make secrets-scan` and `pnpm check` passed. The screen component tests were written after the screens; the read-only tests were seen to fail with read-only switched off.
- Chromium: the new and changed screens were opened at 360 px, tablet and desktop in the four languages with seeded data and looked at; nothing scrolled sideways, no page error, axe clean at 360 px and desktop (one label finding, fixed). All journeys passed (110, 34 skipped by their own settings), `onboarding-approval` after its price-saved message was brought up to Task 5's. Firefox and WebKit: not run.
- A refused empty-menu approval was tried end to end: showing a dish again lets the approval publish.
- `offers_gone` in the price answer names a dish whose offer is on a removed price; `offers_off` now means only an offer that is not below its price.
- Read-only restaurants: the screens, Members and Role switches included, offer no change except finishing open orders.
- Screens after review: a running restore holds every version action and always says its result; no answer re-reads the list and offers a reload. Publish works only once the menu is drawn. While Menuly has paused a menu, the restaurant reads the day changes end. Confirmations take the focus and give it back. Support reads Menuly's pause without actions. Tests cover each; the new behaviour's tests failed first. The confirmations, the no-answer state, the paused and read-only home, and read-only members, role switches and dietary details were looked at in Chromium at 360 px in the four languages, with axe clean; a read-only approval page is covered by its component test only.

**Task 10, journeys and documents:**

- `publishing.spec.ts` (two journeys, both widths, Chromium) passed, with axe on the public page (live, paused, not found), Publish, the start page, the approval page and the team's version, pause and subscription sections with their questions. A diner saw the Owner's Save and the Staff price within 60 s, and going back took far less than 5 minutes. It found no product bug.
- The trial's clock is run at a given time by `services/api/cmd/e2etick`, for the journeys' own database only and in no release; `make e2e` builds it. The pause in the journey is the clock's: the trial end is moved a minute or two ahead. The 05:00 rule and pause at day 30 are proven by the Go tests of `billing`.
- Leftovers fixed test first: the focus after Publish, and no link to the diet details on a read-only start page.
- Build-phase end: `make check` passed (674 s); `make migrate` and `make rlscheck` passed on a new `menuly_ci`; all journeys passed in Chromium (114, 34 skipped, 0 failed, run before the document edits). Firefox and WebKit are not installed here: not run.

**After the final review:**

- Fixed: the team's change of contact details needs a recorded request and tells the Owner; renders have a queue of their own and copy pictures through the disk; a held public menu is confirmed without reading the document, and one address may read it 600 times a minute; a payment or moved trial end that brings a menu back says so when the last email said Menuly had paused it; the log line of a failed render names the version; the clock tool checks the database it would connect to; the journeys' loose assertions; the document findings.
- Worker memory, on a development machine: a first render of 300 dishes in four languages with 300 photos (1,800 files, 147 MB) added 26 to 28 MB to a fresh process without `-race` (`VmHWM` after clearing it, less `VmRSS` before) and took 9.5 s; a price change after it added at most about 4 MB. A render beside a menu page was not measured.
- Behaviour changes each had a test that failed first. The admin screen tests of the contacts form were written after it, and seen to fail with the page as it was; the guard that every role with rollback may record diet details passed at once.
- `make check` passed, `pnpm check` again after the last screen fix; `make migrate` and `make rlscheck` passed on a new `menuly_ci`; `make security-check` passed. All journeys passed in Chromium (114, 34 skipped). The run before had one failure, the contacts form's Save measured while it faded in; fixed. Firefox and WebKit: not run.
- Re-review of the fixes: every finding addressed, nothing critical or important. Left as they are: a worker killed while it copies a photo leaves its unfinished files (`.publish-*`, private) in the media folder, and nothing removes them; the comment "one job at a time" in `menuly-worker.service` is out of date; a development database that ran an earlier form of migration 00059 must be created again.
