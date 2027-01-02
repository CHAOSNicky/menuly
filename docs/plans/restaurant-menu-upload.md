# Restaurant's own menu upload: implementation plan

> **For agentic workers:** use superpowers:executing-plans, one task at a time, on Sonnet 5.6 at the effort the task names. Steps use checkboxes (`- [ ]`).

**Goal:** an Owner or Manager photographs the printed menu, corrects what the AI read, publishes it and writes the translations, with no step by Menuly.

**Specification:** doc 06 §1 (row), doc 02 FR-5.1, FR-8.1, FR-8.2; doc 03 §7, §11, §12; doc 04 §5.9, §5.10, §6.2, §6.3; doc 05 §3.7; doc 09 §4. The register wins: D-17, D-18, D-42, D-111, D-116, D-117, D-120, D-137, D-139, D-145, D-181, D-202.

## Now

- **Phase:** Review and close done; the pull request and the founder's own try with a phone are left.
- **Next action:** the founder asks for the pull request.
- **Checks:** see "Review and close" under Evidence.

## Global Constraints

- The repository is public: placeholders only (`Masala Dosa`, `owner@example.test`).
- **Migration 00063 only**, expand-only (D-75): the release on `main` keeps working on the migrated database.
- The team's upload and translation screens behave as before; their tests change only in import paths.
- AI never reads, suggests or confirms a diet or allergen detail (D-117, D-137).
- **Lock order** as today: `restaurants`, `menus`, categories, dishes, and the publish lock last (`livemenu.Hook.Changed` is the last call of a transaction). The import row is locked after `restaurants`, as `Apply` does now. Where the daily-limit lock (`lockLimit`) is needed, it is taken **before** the import row, as `Retry` and the read job do.
- Every endpoint: a route rule, `openapi.yaml`, `openapitest.Check`, an isolation test and a permission test (Staff refused, another restaurant 404, read-only restaurant 403 on writes).
- Every new text in English, Kannada, Hindi and Tamil (D-139). Every view has loading, empty and error states and an axe run at 360 px and desktop in the task that builds it.
- Doc 04 §6 rows are read by a Go test: after editing them run the Go tests with `GOFLAGS=-count=1`.
- No change to `release.yml` or `deploy.yml`. No AWS command, no deploy.

## Review Focus

1. **The menu changes between the preview and Publish** (a Save on another phone, a row corrected in another tab): Publish is refused and the new menu is shown, nothing goes live unseen. Test: Task 2 `TestPublishNeedsTheMenuSeen`.
2. **Publish is pressed twice on a slow phone:** the dishes are added once. Test: Task 2 `TestPublishTwiceAddsOnce`.
3. **The preview is opened and left:** no dish, language, event, job or email stays behind. Test: Task 2 `TestPreviewLeavesNothing`.
4. **The team has an unapproved draft of a dish that the Owner translates:** the Owner sees and approves against the approved English only. Test: Task 3 `TestRestaurantTranslatesApprovedEnglish`.
5. **A second phone changes an allergen after the tick page opened:** the tick is refused, on a menu that is not live too. Test: Task 2 `TestTickNeedsTheDetailsSeen`.
6. **The phone locks or reloads halfway through checking 60 dishes:** accepted rows are kept and the page opens at the first row not checked. Test: Task 4 `opens at the first row not checked`.

---

## Design notes

### Approaches considered

- *Screens:* (a) copy the admin screens into the restaurant dashboard: two copies drift apart; (b) move them into shared packages that take `api: "admin" | "restaurant"`, as `menu-editor` and `approvals` do. **(b).**
- *Showing a live menu before it is published:* (a) build the merged menu in memory beside the code that adds it: two sets of rules for one result; (b) run the real adding in a transaction, read the preview and roll back. **(b):** the preview is exactly what Publish makes.
- *Naming what was seen:* the hash of the previewed menu cannot be used, because new dishes get new IDs on every run. The token is a hash of what goes in: the approved menu before, and each row with its version and state.
- *Menu not published yet:* (a) one button that adds and publishes; (b) the same preview and tick, then "Add to the menu", then the existing Publish page. **(b):** the Owner can first add photos, and that page already handles an approval that waits.
- *Whose file it is:* (a) a side on every stored file; (b) a purpose of its own, `menu_source_own`. **(b):** paths, limits and `CheckedPages` already go by purpose, so neither side can read or use the other's file.

### Calls made in this plan

1. **Each side sees only its own uploads.** A team upload is not in the restaurant's list, and the other way round (404). The 30 pages a day are shared by both; the limits of files and characters (D-202) count and stop only the restaurant's.
2. **One new capability, `menu.import`**, for the Owner and Managers: the doc 04 §6.3 row "Upload a menu and publish it (D-116)" moves to §6.2. It is not one of the seven switches.
3. **Diet and allergens on a dish while checking:** optional, with the fields of the dish page. Without them the dish shows "not provided". Before adding, one tick confirms the details of all dishes that have any; the server refuses without it. Dishes without details need no tick.
4. **The restaurant's translations are live with its Save** (D-120), only in the picked languages. One that is not complete is refused, in an upload left out and counted, as for the team today.
5. **The restaurant translates approved English only**, also while the team still prepares a menu. Dishes that are not approved are counted as waiting. A draft the team left open is shown in the fields; saving or checking it makes it live.
6. **Languages ticked at the upload are added to the menu's languages,** as in the team's upload; none is removed.
7. **Accepting stays row by row** (D-145). No "accept all".
8. **A menu that Menuly paused** can still take an upload (D-198); it stays paused. A read-only restaurant (D-04) can look at its uploads and change nothing.

### Data: migration 00063

```sql
ALTER TABLE menu_imports ADD COLUMN side text NOT NULL DEFAULT 'team' CHECK (side IN ('team','restaurant'));
ALTER TABLE menu_import_rows ADD COLUMN dietary jsonb;  -- typed by an Owner or Manager; NULL: none
ALTER TABLE menu_import_rows ADD CONSTRAINT menu_import_rows_dietary_item CHECK (dietary IS NULL OR kind = 'item');
-- and the purpose check of media_assets also takes 'menu_source_own'
```

`dietary` is `{dietary_class, jain_friendly, vegan, allergen_state, allergen_codes}`, as in the dish's content JSON. No new table, policy or grant.

### Routes

All under `/api/restaurants/{rid}`; the same handlers as the team's.

| Route | Capability |
| --- | --- |
| `POST /menu-import-files`, `POST …/{aid}/complete`, `GET …/{aid}` (purpose `menu_source_own`; 429 `menu_file_limit`) | `menu.import` |
| `GET, POST /menu-imports`, `GET /menu-imports/estimate`, `GET /menu-imports/{mid}`, `POST …/retry`, `…/discard`, `…/rows`, `PATCH …/rows/{row}`, `GET …/translation-estimate`, `POST …/translate` (409 `daily_translation_limit`) | `menu.import` |
| `GET …/{mid}/preview` → `{live, seen_sha256, menu, not_added, translations_not_added}`; `menu` has the shape of `publications/preview` | `menu.import` |
| `POST …/{mid}/apply` with `{seen_sha256, dietary_confirmed}` | `menu.import` |
| `GET, PUT /translations/{locale}`, `POST …/check`, `…/discard`, `…/confirm` | `translation.approve` |

The files have a path of the `menu-import` section, because `/uploads` belongs to the other session (doc 06 §1.1); under `/menu-imports/…` the contract linter finds the paths ambiguous with `{mid}`. `apply` for the restaurant, live or not: `seen_sha256` is required (422 `seen_sha256: required`) and another one is 409 `content_changed`. `live` is true when a publication exists, paused included. 422 `dietary_confirmed: required` when an accepted dish has details and the tick is missing. The admin route keeps its request without a body, and refuses `dietary` on a row (422 `not_allowed`).

### Events (doc 09 §4)

`import.created` and `import.applied` get an optional `side` (`team`, `restaurant`). `item.dietary_confirmed` is recorded for each dish as with a Save. No new event.

### Screens (restaurant dashboard)

| Path | What |
| --- | --- |
| `/r/:rid/import` | Upload: photos or PDF, languages, pages and pages left today, earlier uploads |
| `/r/:rid/import/:mid` | Check: page picture beside the rows; on a phone the picture stays above the open row. Diet and allergens on each dish |
| `/r/:rid/import/:mid/publish` | The menu as diners will see it, what stays out, the diet tick, then "Publish" on a live menu, "Add to the menu" on one that is not |
| `/r/:rid/translations/:locale` | The translation sheet: English beside the text, "Still correct" for outdated ones |

Ways in: a link on the restaurant's start page and on the menu page, both only with `menu.import`; the empty menu page offers it first. The Languages page links each picked language to its sheet. On a menu that is not live, "Add to the menu" ends with a link to `/r/:rid/publish`.

## File structure

| Where | What |
| --- | --- |
| `services/api/internal/menuimport/` | `side.go` (who may see an upload), `dietary.go` (details of a row), `publish.go` (preview, token, restaurant's apply); changes in `service.go`, `review.go`, `apply.go`, `translate.go`, `handlers.go`, `queries.sql` |
| `services/api/internal/translation/` | the restaurant as actor in `translations.go`, `imported.go`, `handlers.go` |
| `packages/menu-import/` | moved from `apps/admin-dashboard/src/import/`, plus `DietFields.tsx`, `PublishUpload.tsx` |
| `packages/translations/` | moved from `apps/admin-dashboard/src/translations/` (`Sheet`, `SheetRow`, `rows`, `translationsApi`) |
| `packages/dashboard-shell/` | `useLoad.ts`, `LoadError.tsx`, moved from the admin dashboard, used by both packages |
| `apps/restaurant-dashboard/src/` | `ImportRoutes.tsx`, `TranslationRoute.tsx`, routes and links |

## Tasks

### Task 1: The restaurant's own uploads

**Model:** Sonnet 5.6, `high`. **Files:** `migrations/00063_restaurant_menu_upload.sql`; `authz/{capabilities,roles}.go`, doc 04 §6.2 and §6.3; `menuimport/{side.go,service.go,review.go,translate.go,handlers.go,queries.sql}`; `media/uploads.go` and every other use of `PurposeMenuSource`; `httpserver/server.go`; `audit/events.go`, doc 09; `openapi.yaml`, `api-client`; docs 03 §8, §11 and §12, 05 §3.7.

**Produces:** `authz.MenuImport Capability = "menu.import"`; `menuimport.Who{User uuid.UUID; Side string}` with `SideTeam`, `SideRestaurant`, which replaces the `user uuid.UUID` argument of every `Service` method except `Apply`, where the side comes from `Actor.Internal`; `GetImport`, `ImportForUpdate` and `ListImports` take `side`. The jobs pass no side and get it with the row. `media.PurposeMenuSourceOwn = "menu_source_own"`; `CheckedPages` is called with the purpose of the side.

- [x] Failing tests: `TestSidesDoNotMix` (every route, both ways, 404; neither list names the other's; neither side can start an import from, complete or read the other's file); `TestRestaurantUploadsAndReads` (upload, estimate, start, read, correct, accept, as Owner and as Manager); `TestPageLimitIsShared` (20 pages by the team, 11 by the restaurant → 409 with `pages_left` 10); `TestImportPermissions` (Staff 403, other restaurant 404, read-only restaurant 403 on writes and 200 on reads); `TestMenuFileLimit` (the 101st menu file of the restaurant in 24 hours 429, the team's upload not refused); `TestTranslationLimit` (characters of `ai_runs` in 24 hours plus the estimate above 200,000 → 409, nothing queued; a job that reaches the limit, by rows accepted meanwhile or by a second upload, stops before the send with `translate_error` `daily_translation_limit`; the team not refused and not counted).
- [x] Migration, `make migrate`, `make rlscheck`, `sqlc`, code. The translation limit sums `(input_ref->>'characters')::int` of purpose `translation`, of the restaurant's imports (`input_ref->>'import_id'`), under `lockLimit`, in `Translate` and again in `translateNext` before each group. Both take `lockLimit` before the import row. An import of the release before this task is `team`.
- [x] Quick checks, commit, push.

### Task 2: Publishing what was checked

**Model:** Sonnet 5.6, `high`. **Files:** `menuimport/{dietary.go,publish.go,apply.go,review.go,handlers.go,queries.sql}`; `translation/imported.go` and `publish` in `translations.go`; `httpserver/server.go`; `openapi.yaml`, `api-client`; docs 03 §7 and §12, 04 §5.10, 05 §3.7.

**Consumes:** `Who`, `SideRestaurant`; `content.ApprovedMenu`, `content.PreviewOf`, `content.PublishHash`; `publishing.CurrentOf` (live means its state is not `not_published`). **Produces:** `Row.Dietary *Dietary`, `RowEdit.Dietary *Dietary` (absent: unchanged; all empty: removed); `Service.Preview(ctx, rid, a teamchange.Actor, id) (Preview, error)`; `Service.Apply(ctx, rid, a teamchange.Actor, id, in ApplyInput) (Applied, error)` with `ApplyInput{Seen *[32]byte; DietaryConfirmed, MayConfirm bool}`.

- [x] Failing tests for details: a row keeps them through a reload; unknown class or allergen code 422 with the codes of the dish form; a change puts the row back to `pending`; refused on a section and on a team upload.
- [x] Failing tests for adding: `TestRestaurantAppliesApproved` (dishes, translations and languages approved as `restaurant_approver`, no notice to the Owner, no email; an incomplete translation left out and counted); `TestApplyOnALiveMenu` (one new version with the dishes, existing dishes, prices and sold-out marks unchanged, one render job); `TestDraftChangesNothingLive` (upload, read, correct and accept write no version and no render job); `TestApplyBeforePublication` (approved, no version; the Publish page's preview then shows them); `TestDietaryNeedsTheTick` (422 without; with it each dish confirmed by the person who pressed Publish; no details, no tick needed); `TestPublishNeedsTheMenuSeen` (a Save and a corrected row each give 409); `TestTickNeedsTheDetailsSeen` (not live: an allergen changed after the preview gives 409 and confirms nothing); `TestPublishTwiceAddsOnce` (second call 409 `import_closed`, also when both run at once); `TestPreviewLeavesNothing` (counts of rows in the menu, audit, job and import tables equal before and after); `TestPreviewIsWhatGoesLive` (the preview's names, prices, sections, diet and allergens equal those of the public menu after the render).
- [x] `Preview` runs the same `apply`, as ticked and with `MayConfirm`, without the token check, and ends the transaction with a private sentinel error, so it rolls back. The token is SHA-256 over `PublishHash` of the approved menu before adding, the import's ID and locales, and each row's ID, version and state in ID order; `Apply` computes it under the locks, before adding.
- [x] `translation.publish` takes capacity `restaurant_approver` for an actor that is not internal; `AddImported` treats such an actor as `pass.Ended`. Quick checks, commit, push.

### Task 3: The restaurant writes its translations

**Model:** Sonnet 5.6, `high`. **Files:** `translation/{translations.go,languages.go,imported.go,handlers.go}`; `httpserver/server.go`; `openapi.yaml`, `api-client`; docs 02 FR-8.1, 03 §12, 04 §5.9.

**Produces:** one function that answers, for an actor, "is this Save live at once?" (not internal, or onboarding ended) and "which English?" (drafts only for the team before onboarding ends); `Save`, `Check`, `Confirm`, `Discard`, `Source`, `LoadSheet` and `Languages` use it. `LoadSheet(ctx, tx, rid, a teamchange.Actor, locale)`, `Languages(ctx, tx, rid, a teamchange.Actor)`.

- [x] Failing tests: `TestRestaurantSaveIsLive` (before and after publication; a new version only when live; capacity `restaurant_approver`; no notice); `TestRestaurantOnlyPickedLanguages` (409 `language_not_picked`, also after onboarding); `TestRestaurantConfirmsOutdated` ("Still correct" live at once; refused when the English changed again); `TestRestaurantTranslatesApprovedEnglish` (an approved dish with an open team draft: the sheet shows the approved English and a Save is for it; a dish that is only a draft is counted, not listed; the Languages page counts the saved translation as up to date); `TestRestaurantTakesAnOpenDraft` (check and save of a team draft go live; one that waits in a review request 409); incomplete 422 with the field; permissions (Staff 403) and isolation on the five routes.
- [x] Code. The team's tests pass unchanged except for the new argument. Quick checks, commit, push.

### Task 4: Uploading and checking in the restaurant dashboard

**Model:** Sonnet 5.6, `medium`. **Files:** new `packages/menu-import`; `packages/dashboard-shell/src/{useLoad.ts,LoadError.tsx}`; `packages/menu-editor/src/uploads.ts` (target `menu` for both sides); both dashboards' routes; `RestaurantHome.tsx`, `MenuScreen.tsx`; `i18n` area `menuImport`.

**Produces:** `<UploadPage api rid base />`, `<CheckPage api rid mid base />`; `importApi(client, api, rid)`. `base` is the path of the upload screens, `/restaurants/:rid` or `/r/:rid`.

- [x] Move the files and their tests first, with the admin dashboard green, in a commit of its own.
- [x] Failing page tests: the restaurant's pages call only `/api/restaurants/…`; `opens at the first row not checked`; the limits' messages; a read-only restaurant sees no button that changes anything; the links on the start and menu pages only with `menu.import`; the empty menu offers the upload.
- [x] A phone first: at 360 px the page picture stays in view above the open row, and every button is at least 44 px high. The file field takes several files and offers the camera; HEIC is refused with the text of D-181.
- [x] Texts for a restaurant where the team's wording does not fit ("Back to the restaurant", "Read a printed menu"). Browser check at 360 px and desktop with axe. Commit, push.

### Task 5: Diet details and Publish

**Model:** Sonnet 5.6, `medium`. **Files:** `packages/menu-import/src/{DietFields.tsx,PublishUpload.tsx,RowEditor.tsx,AddToMenu.tsx}`; `packages/menu-editor` (share the diet and allergen fields of the dish form); `apps/restaurant-dashboard/src/ImportRoutes.tsx`; `i18n`.

**Consumes:** `ShownMenu`, `brandingBase` from `@menuly/branding`; the preview and apply routes.

- [x] Failing page tests: details are typed on a dish of the restaurant's upload and absent in the team's; the tick is shown only when an accepted dish has details, lists those dishes with what they say, and Publish waits for it; the preview shows the menu, the rows that stay out with the reason, and possible doubles that were accepted; only the menu that is drawn can be published; 409 `content_changed` shows the new menu and says so; not live: the same page with "Add to the menu", then the link to the Publish page; an approval of the team's menu that waits is named with its link.
- [x] After Publish: how many dishes went live, where the menu stands (`MenuState`), links to the translations still missing. Browser check at 360 px and desktop with axe. Commit, push.

### Task 6: The translation sheet in the restaurant dashboard

**Model:** Sonnet 5.6, `medium`. **Files:** new `packages/translations`; `apps/admin-dashboard/src/translations/TranslationRoutes.tsx`; `apps/restaurant-dashboard/src/{TranslationRoute.tsx,LanguagesRoute.tsx,routes.tsx}`; `i18n` area `translation`.

**Produces:** `<Sheet api rid locale … />`, `translationsApi(client, api, rid, locale, changeRequest?)`.

- [x] Move first, admin green, in a commit of its own.
- [x] Failing page tests: the restaurant's sheet calls only its own routes and shows no change-request bar; the button says that the text goes live; "Still correct" on an outdated row; only picked languages are offered, with a link to pick others; the Languages page links to each picked language; a read-only restaurant reads and changes nothing; leaving with unsaved text asks first.
- [x] Browser check at 360 px and desktop with axe. Commit, push.

### Task 7: Journeys and documents

**Model:** Sonnet 5.6, `medium`. **Files:** new `e2e/journeys/own-menu-upload.spec.ts`; `e2e/lib/db.ts` (reset); `e2e/journeys/{menu-import,translations,languages-layout}.spec.ts` where paths of texts moved; docs 02 FR-5.1 and the criterion of E5 on diet details (a person types them, only the tick confirms them), 03 §8 and §11, 04, 05, 06 §5 (limits that no longer hold), 09, 12 §5.

- [x] Journey 1, a menu that was never live: the Owner uploads two pages, corrects a price, rejects a dish, sets "Veg" on one, adds them with the tick, publishes, and a diner's page shows the dishes and "Veg".
- [x] Journey 2, a live menu: a Manager uploads a page; the public menu is unchanged while the page is checked; a possible double is shown; after Publish the public menu has the new dish. Then the Manager writes a Kannada translation and reads it on the public menu.
- [x] Both at 360 px and desktop, with axe, in Chromium; Staff see no link, and the address shows the "no access" page.
- [x] Documents describe the current state. `make check`, `make migrate` and `make rlscheck` on the local stack, the journeys above with `menu-import`, `translations`, `publishing` and `languages-layout`. Commit, push.

## Exit check

- [ ] As the Owner of a new test restaurant, photograph a menu with a phone (on a real iPhone once from the camera and once from the library), correct the draft, publish it and open the public menu (the founder).
- [x] On a live menu the draft changes nothing until Publish, and possible doubles are shown.
- [x] The daily page limit is the team's; Staff are refused; no other restaurant's upload can be read.
- [x] The restaurant writes a translation and confirms an outdated one.
- [x] The screens work in four languages.

## Evidence

Build checks are in the "Now" block. The new screens were also opened in a browser against a faked server at 360 px and desktop, in English and Tamil, with no axe finding; Kannada and Hindi were not looked at there.

Decided during the build, for the review to weigh:

- A restaurant's menu files go under `/menu-import-files`: the contract linter refuses them beside `/menu-imports/{mid}` as ambiguous.
- The preview also answers the rows that stay out and why, which only the server's adding knows.
- Opening at the first unchecked row, the picture following it and the pinned picture are the restaurant's screens only.
- The translation sheet says in one line that saved text shows on the public menu, or does once the menu is first published.
- "Make live" on a row the team left checked saves the same text, because the server's check takes drafts only.
- While the team prepares a first menu, the Owner's Languages page counts approved English only (design call 5); the `translations` journey expects 2 entries before the approval and 5 after. Counting the dishes still being prepared would be a change to `Languages`.
- The launch check is in doc 12 under G4.

### Review and close

Fixed, each with a test that failed first where behaviour changes:

- The publish page reads the preview before the rows, so the details beside the tick are never older than the token.
- The row a person types in stays open when a new draft reopens an earlier one.
- A Publish whose answer was lost: the page then says that the upload was added, with the menu's state.
- Dishes that join a hidden section of the same name are named before adding.
- The token covers the translations that the rows' own price labels have already.
- The text of the translation limit says 24 hours, as D-202 does.
- The restaurant's upload, check, publish and translation screens are in `languages-layout`, in four languages at 360 px and desktop.
- `TestPagePaused` of the public menu ran its two cases in a random order and failed by chance; the order is fixed now.

Not changed, with the reason:

- A group of texts that the AI provider refuses is sent again one by one and counted once: D-202 limits what is translated, and the refused group is not. Noted in doc 06.
- No maximum number of rows added by hand to one upload: the documents give no figure, and dishes typed on the menu have none either. Noted in doc 06.

Checks: the journeys `own-menu-upload`, `languages-layout`, `translations` and `publishing` passed (Chromium, desktop and 360 px), and every part of the full check passed with its database tests; `TestPagePaused` failed in the first run and its package was run again three times after the fix. No migration changed after the build, so `make migrate` and `make rlscheck` were not run again. Not run: CI, Firefox, WebKit, a real phone.
