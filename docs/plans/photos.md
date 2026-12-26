# Photos: implementation plan

## Now

- **Done:** the founder's five questions are answered and recorded (D-182 to D-184); the plan was approved on 2026-12-25, with the two texts of design notes 6 and 14; the build (Tasks 1 to 10) and its end checks are finished; the three reviews of the whole branch are done and their findings fixed (Evidence, "Review and close").
- **In progress:** Review and close: the security scan, the full `make check` and all journeys are done; waits for the founder's answer on the pull request.
- **Answered:** during onboarding, "Remove photo" by the team takes away only its own open photo when there is one (D-185); built.
- **Answered:** one restaurant uploads at most 400 dish photos in 24 hours, the team's included (D-186); built.
- **Question for the founder:** open the pull request?
- **Traps:** `.github/workflows/ci.yml` runs `go test` without `make`, so the build tag of Task 1 goes there too; the restaurant row is locked first (`teamchange.Gate`), then review requests, the menu, categories, items, translations; a team handler sets `Actor.Notify`, or the Owner gets no email; on the restaurant routes of the admin dashboard a Photographer gets 404, not 403 (the access model hides restaurants from that role, doc 04 §6.1, D-41a).
- **Next action:** when the founder asks for the pull request: close the documents (doc 13 §4: `docs/STATUS.md`, then delete this file), open it, and get CI green.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:subagent-driven-development. Every build task goes to an implementer subagent on Sonnet 5.6 at the effort of its **Model** line, never Haiku. Steps use checkbox (`- [ ]`) syntax.

**Goal:** the restaurant or the Menuly team adds one photo to each dish, on the dish's page or many at once on a Photos page, by the same rules as the rest of the menu.

**Architecture:** the upload base of the AI menu reader (`internal/media`) gets two more purposes; its worker makes the small pictures of a dish photo when it checks the file. A photo is governed content: its versions, approvals and place in the onboarding approval live in `internal/content` next to the text versions. A small package `internal/photos` holds the Photos page's Save and the private picture links; `internal/catalog` calls the same content functions from the dish's one Save.

**Tech stack:** as today, plus one Go module for WebP: `github.com/gen2brain/webp` v0.6.4 (MIT, no C code), and `golang.org/x/image/draw` from a module already used.

**Spec:** doc 06 §1 (row Photos), §1.1; doc 02 E7, §4.3; doc 03 §8; doc 04 §5.3, §6, §7 invariants 3, 7, 8, 12, 17, 23, 24; doc 05 §3.6, §3.13; doc 09 §4.6, §4.9; D-21, D-22, D-30, D-62, D-66, D-83, D-99, D-116, D-119, D-139, D-143, D-144, D-181 to D-184.

## What the founder will see

1. **On a dish's page** there is a photo field: the picture, "Add photo" or "Change photo", and "Remove photo". It goes with the page's one Save.
2. **A Photos page** in both dashboards lists the dishes by category with their picture. Several files are picked at once; each gets its dish from a list; one tick and one Save cover them all.
3. **The restaurant** ticks once: "These photos show our real dishes, unchanged, and we may use them."
4. **The team** says whether the photos are from the restaurant or are AI images, and ticks the checklist. During onboarding the photos wait for the restaurant's approval. After it, the team needs the recorded request, and the Owner is told.
5. **The Owner's approval of the menu** shows each dish's photo. A photo can be sent back with a comment. When the menu has photos from the team, the approval needs one more tick.
6. **A change request** takes a screenshot, a note, or both.

Not in this task: photos on the public menu (Publishing and Public menu and QR), the picture shown when a dish has no photo (Branding and menu designs), cropping, photos taken by Menuly (next phase, D-182).

## Global Constraints

- The repository is public: tests use made-up pictures drawn in code and names like `Masala Dosa`; never a real photo or chat screenshot.
- **Migrations 00027 and 00028 only** (00029–00031 stay free), expand-only (D-75): the release on `main` today still works on the migrated database.
- Accepted files: JPEG, PNG, WebP for these purposes; no PDF, no HEIC (D-181). At most 25 MB and 50 megapixels. The worker decides from the file's first bytes, never from the declared type.
- Renditions: WebP and JPEG at widths 320, 640 and 1280 px (D-30), never wider than the picture. No metadata survives.
- **Nothing public:** every object stays under `media/` in the private bucket; pictures are read through links signed for 15 minutes, made only after login (D-184). Nothing is written to `media/published/`.
- Capabilities are checked by name on the server, never by role name.
- The source of a photo is stored and never returned by an API that a dashboard shows (D-119).
- **Lock order:** restaurant row, review requests (ascending ID), menu, categories, items (ascending ID), translations. The item's row lock guards its photo versions.
- File names, comments, the person who asked, notes and signed links never reach a log or an event.
- Every new text exists in English, Kannada, Hindi and Tamil in the same commit (D-139).
- API sections owned here: `photos` (`/photos`) and new purposes of `media`; every changed endpoint is in `openapi.yaml`, with `packages/api-client/src/schema.d.ts` regenerated.

## Review Focus

- **Two files for the same dish in one Save:** refused before anything is saved, with the message at the second file (Tasks 4 and 8).
- **The connection drops while ten files upload:** the failed ones say so and can be tried again; the others stay (Tasks 7 and 8).
- **Someone else changed the dish's photo meanwhile:** nothing is saved, the person is told which dish, the uploaded files stay on the page (Tasks 4 and 8).
- **Odd pictures:** taken sideways, see-through PNG, very tall, smaller than 320 px: upright, on white, never stretched or enlarged (Task 1).
- **A page left open for an hour:** its pictures still load (Task 5).

## Design notes

1. **WebP library.** Go has no WebP encoder, and the release is built without C code for the small arm64 server, so libvips would need a changed release and server. `gen2brain/webp` is the WebP library itself translated to Go. Its build tag `nodynamic` keeps it from looking for a library on the machine; the tag is set in the `Makefile`, `ci.yml` and `infra/scripts/build-release.sh`. `release.yml` and `deploy.yml` do not change. If Task 1 misses its time or memory limit, the build stops and the founder is asked.
2. **Small pictures are made when the file is checked**, not at approval: the dashboards and the approval need them before that. They stay private. This changes FR-7.6 and doc 03 §8, a recommendation (**[R]**), not a decision.
3. **States of a photo version:** `waiting`, `changes_requested`, `approved`, `superseded`. At most one open (`waiting` or `changes_requested`) and one approved version per dish. The dish shows its open version, else its approved one.
   - Owner or Manager: approved at once (`restaurant_approver`, `in_app_save_and_approve`).
   - Team during onboarding: `waiting`; the onboarding approval approves it.
   - Team after onboarding: approved at once on the request (`menuly_on_request`), and the Owner is told (kind `photo`).
   - A photo that is approved at once supersedes both the open and the approved version of the dish; a `waiting` one supersedes only the open one, until it is approved.
   - Remove: the open and the approved version both become `superseded` and the dish has no photo; files are kept. During onboarding the team's Remove takes only the open version when there is one (D-185). The team needs a request for it after onboarding; only hiding needs none (D-144).
4. **Save names what it replaces** (`replaces`: the shown version, or null). A mismatch answers 409 `photo_changed` and saves nothing. A Save of many photos is one transaction: all or none, at most 60.
5. **How each photo is confirmed (D-183)** is stored on its version with who and when: `in_app`, `onboarding_approval` or `change_request`. The one tick of the restaurant is stored on every photo of that Save, with all four points of the original-photo checklist. The team sends the checklist point by point: four for an original (`actual_dish`, `no_added_or_removed_ingredients`, `no_portion_change`, `no_material_change`), three for an AI image (`matches_description`, `no_absent_ingredients`, `resembles_actual_dish`). After onboarding the team also ticks, for photos from the restaurant, that the restaurant confirmed its rights.
6. **The Owner's tick at the approval** reads: "The photos match our dishes, and we may use the photos we sent." The first sketch said "These photos show our dishes". An AI image does not show the real dish, and the screen does not label it (D-119), so the Owner should not be asked to say so. The tick is needed when the menu shows at least one waiting photo; without it the answer is 422 and nothing is approved.
7. **AI images (D-99):** only the team sends `ai_generated`. It is refused with 409 `photo_original_exists` when the dish shows an original photo. A restaurant's upload is always `restaurant_original`, and an original replaces an AI image any time.
8. **A photo the team edited:** the team uploads the finished picture and, in a second optional field on the dish's page, the photo as the restaurant sent it. Both are kept (D-66). The Photos page is for photos that were not edited.
9. **Upload paths per purpose,** because each needs another capability: `/uploads` (menu pages, as today), `/photos/uploads` (`dish_photo`), `/change-requests/uploads` (`change_request_proof`). Each path reads only uploads of its own purpose, so Support, who records requests, cannot read a menu upload.
10. **Picture links:** `GET …/photo-versions/{pid}/image?w=320|640|1280` checks the login and the restaurant, then redirects to a link signed for 15 minutes. The menu answer holds only the version's ID, so a page left open keeps working. The answer is `Cache-Control: private, max-age=600`.
11. **The screenshot** becomes one clean picture like a menu page (`media/evidence/…`), opened only by those who may record requests. The event says only that there is one.
12. **Emails before pictures:** the worker runs one job at a time. `media.validate` gets a lower priority, so 60 photos do not hold back a login code.
13. **Capabilities:** no new ones. Restaurant: `photos.supplied.upload`, `photos.approve` and `photos.rights.confirm` together (Owner, Manager). Team: `restaurants.photos.upload` and `restaurants.photos.rights_record` (Platform Owner, Menuly Admin). The Photographer's two stay stored and unused in this phase (D-182).
14. **The message for an iPhone file (HEIC).** D-181 fixes: "This photo format is not supported. Upload it from your iPhone, or save it as JPEG or PDF first." Dish photos and screenshots take no PDF, so here it would send people to a second refusal. For these two places the text is (approved by the founder, 2026-12-25; D-181): "This photo format is not supported. Upload it from your iPhone, or save it as JPEG first."

### Limits to record in doc 06 at the close

- After a switch back to the release before Photos, a menu approval that is open and holds photos must be cancelled and sent again.
- An uploaded file that is never saved on a dish stays in private storage; nothing removes it.
- Colour profiles are dropped: a photo from a phone with a wide-colour camera can look slightly less strong.
- The 15-minute target for 60 photos (D-83) is tested here on another machine; the test on the real server belongs to Testing and rehearsal.

### Screens and endpoints

| Screen | Endpoints (admin paths start with `/api/admin`) |
|---|---|
| Dish page | `POST …/photos/uploads`, `POST …/photos/uploads/{aid}/complete`, `GET …/photos/uploads/{aid}`; `POST …/items` and `POST …/items/{iid}/revisions` with `photo`; `GET …/photo-versions/{pid}/image` |
| Photos page | the same uploads; `GET …/menu`; `POST …/photos` |
| Menu approval | `GET …/onboarding-approvals/current` with `photo`; `approve` with `photos_confirmed`; `request-changes` with photo targets |
| Record a request | `POST /api/admin/…/change-requests/uploads` (and complete, read); `POST …/change-requests` with `screenshot_asset_id`; `GET …/change-requests/{id}/screenshot/image` |

**Journeys touched:** new `photos.spec.ts`; `onboarding-approval`, `menu-import` (shared upload code), `menu-entry`, `one-save`, `languages-layout` (the new page at 360 px).

### Files

```text
services/api/migrations/{00027_photo_uploads,00028_photo_versions}.sql
services/api/internal/media/{renditions,uploads,validate_job,handlers}.go, queries.sql
services/api/internal/content/{photo,onboarding}.go, queries.sql
services/api/internal/photos/{service,handlers}.go, queries.sql
services/api/internal/catalog/{catalog,items,handlers}.go
services/api/internal/teamchange/{gate,requests,handlers}.go
packages/menu-editor/src/{uploads.ts,PhotoField.tsx,PhotoTerms.tsx,PhotosScreen.tsx,ItemForm.tsx,useChangeRequest.tsx}
packages/approvals/src/MenuApproval.tsx
packages/i18n/src/{en,kn,hi,ta}/{photo,upload}.ts
e2e/journeys/photos.spec.ts
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1 to 3, **B** Tasks 4 to 6, **C** Tasks 7 to 9, **D** Task 10 and the end checks. For every task: write the named tests and see them fail, build, see them pass; then "quick checks" (the named tests, format and lint of what changed, `sqlc` output current), tick the steps here, commit and push.

### Task 1: Small pictures of a dish photo

**Model:** Sonnet 5.6, `high` (uploads, memory).
**Files:** create `internal/media/renditions.go`, `renditions_test.go`, `renditions_bench_test.go`, `migrations/00027_photo_uploads.sql`; change `internal/media/{uploads,validate_job}.go`, `queries.sql`, `internal/audit/events.go`, `services/api/go.mod`, `Makefile`, `.github/workflows/ci.yml`, `infra/scripts/build-release.sh`; docs 03 §8 (when pictures are made, prefixes `renditions/` and `evidence/`), §9 (the job that starts at approval leaves), its library line and the line on read links, 05 §3.6, 09 §4.9, 10 §3 (worker row).
**Interfaces — Produces:**

- `const PurposeDishPhoto = "dish_photo"`, `const PurposeChangeProof = "change_request_proof"`
- `type Rendition struct { Format string; Width, Height int; Data []byte }` and `func renditions(page *image.RGBA) ([]Rendition, error)`
- `func CheckedAssets(ctx context.Context, tx pgx.Tx, rid uuid.UUID, assets []uuid.UUID, purpose string) (map[uuid.UUID][32]byte, error)`: the SHA-256 of each asset that is valid and of that purpose; the others are missing from the map
- `func RenditionKey(ctx context.Context, tx pgx.Tx, rid, asset uuid.UUID, width int) (string, error)`: the WebP at least that wide, else the widest; `ErrNoObject` when there is none

Migration 00027 (with a working Down): `media_assets.purpose` accepts `menu_source`, `dish_photo`, `change_request_proof`; table `media_renditions (id, restaurant_id, asset_id, format CHECK webp|jpeg, width, height, byte_size, storage_key UNIQUE, created_at, UNIQUE (asset_id, format, width), FK (restaurant_id, asset_id))` with the RLS policies and grants of `media_pages`; the foreign key `change_requests (restaurant_id, screenshot_asset_id) → media_assets (restaurant_id, id)`; `team_changes.kind` accepts `photo`. Publishing adds its own columns to `media_renditions`.

- [x] Tests first, in `renditions_test.go`: `TestRenditionSizes` (3000×2000 gives widths 320, 640, 1280 in both formats, heights 213, 427, 853, ±1; 500×400 gives 320 and 500; 200×100 gives 200 alone; 40×3000 keeps its shape); `TestRenditionFormats` (each decodes with `golang.org/x/image/webp` or `image/jpeg`, and the corner colours of the `corner` fixture are where they were); `TestEncoderUsesNoSystemLibrary` (`webp.Dynamic()` answers the error `webp: dynamic disabled`).
- [x] Tests first, in `validate_job_test.go`: `TestDishPhotoGetsRenditions` (six rows and objects at `media/renditions/{rid}/{asset}/{width}.{webp,jpg}`, no row in `media_pages`, the original at `media/originals/`); `TestSidewaysDishPhotoIsUpright`; `TestClearPNGBecomesWhite`; `TestDishPhotoRefusesPDF` (a PDF declared as JPEG is refused with `wrong_type`, for both new purposes); `TestProofBecomesOnePicture` (one `media_pages` row at `media/evidence/{rid}/{asset}.jpg`, no rendition); `TestDishPhotoTwiceSameResult`; `TestFailedDishPhotoLeavesNoPicture`; `TestRenditionsHoldNoMetadata`.
- [x] Build `renditions`: `draw.CatmullRom` from the upright picture of `photo()`; WebP quality 80, method 4; JPEG quality 82. Widths are 320, 640 and 1280 where narrower than the picture, plus the picture's own width when that is at most 1280. `ValidateArgs.InsertOpts` gets `Priority: 2`. The event `media.upload_requested` accepts the two new purposes. New audit event `media.renditions_generated` (version 1: `asset_id`, `formats`, `widths`, `ms`), recorded with the accepted dish photo.
- [x] Set the tag: `export GOFLAGS := -tags=nodynamic` in the `Makefile`, `GOFLAGS` in the Go jobs of `ci.yml`, `-tags nodynamic` in `build-release.sh`; the release build for arm64 is made once by hand and `file` says "statically linked".
- [x] Benchmark, `BenchmarkPhotoBatch`: 40 photos of 12, 15 of 24 and 5 of 48 megapixels (made in code), one at a time from bytes to renditions, storage left out. **Limits here:** at most 5 minutes for the 60 on one CPU (`GOMAXPROCS=1`), and at most 813 MB peak memory for the process (`/usr/bin/time -v`), the peak of a menu page today. Numbers go under Evidence. Over a limit: stop and ask the founder.
- [x] Quick checks; `make migrate` and `make rlscheck` on the local database, up, down and up again.

### Task 2: Upload paths for photos and screenshots

**Model:** Sonnet 5.6, `high` (permissions).
**Files:** `internal/media/{uploads,handlers}.go`, `queries.sql`, `internal/httpserver/server.go`, `internal/authz/capabilities.go` (table texts only), `openapi.yaml`, `packages/api-client/src/schema.d.ts`; docs 03 (API table), 04 §6.1, §6.2.
**Interfaces — Consumes:** the two purposes. **Produces:** `func (h *Handlers) For(purpose string) *Handlers`; `Service.Request`, `Complete` and `Get` take the purpose and answer 404 for an upload of another one. Paths: `/api/restaurants/{rid}/photos/uploads` (capability `photos.supplied.upload`), `/api/admin/restaurants/{rid}/photos/uploads` (`restaurants.photos.upload`), `/api/admin/restaurants/{rid}/change-requests/uploads` (`restaurants.change_requests.record`), each with `POST`, `POST /{aid}/complete`, `GET /{aid}`. The body is that of `/uploads`, and `purpose` must be the path's.

- [x] Tests first: `TestUploadPathTakesOnlyItsPurpose`; `TestUploadOfOtherPurposeNotFound` (complete and read, both ways); `TestPhotoUploadRefusesPDFAndHEIC` (422 `unsupported`, `heic_not_supported`); `TestPhotoUploadPermissions` (Owner and Manager yes, Staff 403; Platform Owner and Menuly Admin yes, Support 403, Photographer 404 by doc 04 §6.1 and D-41a); `TestProofUploadPermissions` (Support yes); `TestPhotoUploadOfOtherRestaurantNotFound`; the menu upload tests pass unchanged.
- [x] Build; the row of doc 04 §6.1 for `restaurants.photos.upload` and `restaurants.photos.rights_record` reads "Upload restaurant-supplied photos and AI-generated images, and record the restaurant's rights confirmation (D-22, D-99, D-101, D-183)", and the photography row "Photography jobs (next phase, D-182)", in the code table and the document.
- [x] Quick checks, the OpenAPI contract tests included.

### Task 3: Screenshot of a change request

**Model:** Sonnet 5.6, `high` (private evidence).
**Files:** `internal/teamchange/{requests,handlers}.go`, `queries.sql`, `internal/httpserver/server.go`, `openapi.yaml`; docs 05 §3.13, 09 §4.6.
**Interfaces — Consumes:** `media.CheckedAssets`, `PurposeChangeProof`, `media.Pages`. **Produces:** `RequestInput.Screenshot *uuid.UUID` (JSON `screenshot_asset_id`); `Request.HasScreenshot bool` (JSON `has_screenshot`); `GET /api/admin/restaurants/{rid}/change-requests/{id}/screenshot/image`, 302 to a 15-minute link, capability `restaurants.change_requests.record`, `Cache-Control: private, no-store`.

- [x] Tests first: `TestRequestNeedsNoteOrScreenshot` (neither: 422 `note` `required`; each alone and both: 201); `TestScreenshotMustBeChecked` (pending, refused, a dish photo, or another restaurant's: 422 `screenshot_asset_id` `not_ready`); `TestScreenshotOpensForTheTeamOnly` (Support 302, Photographer 404, another restaurant 404, a request without one 404); `TestRequestEventHasNoPersonalData` extended: `has_screenshot` is true, no asset ID, no link.
- [x] Build; quick checks.

### Task 4: Photo versions

**Model:** Sonnet 5.6, `high` (governed content, database rules).
**Files:** create `migrations/00028_photo_versions.sql`, `internal/content/photo.go`, `photo_test.go`; change `internal/content/queries.sql`, `internal/catalog/items.go` (archive), `internal/teamchange/gate.go` (`KindPhoto Kind = "photo"`), `internal/audit/events.go`, `openapi.yaml` (the notice kind `photo`) and the generated client, `internal/notify/templates/team_changes.{en,kn,hi,ta}.txt` with `team_changes_templates_test.go` and the notice text in `packages/i18n` ("photo changed"), so that the kind is complete from the first commit; docs 04 §5.5, §7 (15, 23, 24), 05 §3.6, §3.13, 09 §4.6, §4.9.
**Interfaces — Consumes:** `media.CheckedAssets`, `teamchange.Pass`. **Produces:**

```go
type PhotoTerms struct {
	Source    string          // empty for the restaurant
	Confirmed bool            // the restaurant's tick; for the team: the restaurant confirmed its rights
	Checklist map[string]bool // the team's
}
type PhotoChange struct {
	Item     uuid.UUID
	Replaces *uuid.UUID // the shown version, nil: none
	Asset    *uuid.UUID // nil: remove the photo
	Original *uuid.UUID // the team: the photo as received, when Asset is edited
}
type Photo struct {
	ID     uuid.UUID
	Item   uuid.UUID
	State  string // waiting, changes_requested or approved
	Comment *string
	SHA256 [32]byte
}
func LockRequestsOfItems(ctx context.Context, tx pgx.Tx, rid uuid.UUID, items []uuid.UUID) ([]uuid.UUID, error)
func SetPhotos(ctx context.Context, tx pgx.Tx, p teamchange.Pass, rid uuid.UUID, a teamchange.Actor, locked []uuid.UUID, terms PhotoTerms, changes []PhotoChange, now time.Time) error
func ShownPhotos(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (map[uuid.UUID]Photo, error) // by item
```

Migration 00028: `photo_versions (id, restaurant_id, item_id, version_no, source CHECK restaurant_original|ai_generated, source_asset_id NOT NULL, edited_asset_id, content_sha256 32 bytes, integrity_checklist jsonb NOT NULL, state, review_comment, confirmed_by, confirmed_at, confirmed_via CHECK in_app|onboarding_approval|change_request, created_by, created_at)`; tenant-safe foreign keys to the item and both assets; `UNIQUE (restaurant_id, id)`; `UNIQUE (item_id, version_no)`; partial unique indexes for one open and one approved version per item; the three `confirmed_*` set together, and always on an approved version; a trigger that lets only `state`, `review_comment` and, once, `confirmed_*` change; RLS and grants as `menu_item_revisions`. `menu_items.approved_photo_version_id` with its foreign key, and a deferred rule like `approved_revision_rule` (migration 00010): it points only to an approved version of the same dish. `content_sha256` is the hash of the shown file (edited, else as received).

- [x] Tests first: `TestRestaurantPhotoIsApprovedAtOnce` (version, approval row with target `photo_version`, `approved_photo_version_id`, all four checklist points, `in_app`); `TestTeamPhotoWaitsDuringOnboarding`; `TestTeamPhotoAfterOnboardingNeedsRequest` (without: 409 `change_request_required`; with: approved, `change_request`, one Owner's notice of kind `photo` per dish, and an email that says "photo changed" with no link); `TestReplaceKeepsTheOldVersion`; `TestRemovePhoto`; `TestRemoveAndReplaceWithTwoVersions` (an approved and a waiting photo: Remove leaves none, an Owner's new photo leaves only itself, a team's new photo during onboarding replaces only the waiting one); `TestApprovedPhotoPointerRule` (another dish's version or an unapproved one is refused by the database); `TestPhotoChangedMeanwhile` (409 `photo_changed`, nothing saved, also with 3 photos of which one is stale); `TestSameDishTwice` (422 `photos[1].item_id` `duplicate`); `TestTermsRequired` (restaurant without the tick 422 `confirmed` `required`; team without a source 422, with a missing or false point 422 `checklist` `incomplete`, an original after onboarding without `Confirmed` 422; a removal needs none); `TestRestaurantCannotSendASource` (422 `source` `not_allowed`); `TestAIImageOnlyWithoutOriginal` (409 `photo_original_exists`; allowed over an AI image; an original replaces an AI image); `TestEditedPhotoKeepsBothFiles`; `TestPhotoMustBeChecked` (pending, refused, other purpose, other restaurant: 422 `asset_id` `not_ready`); `TestArchivedDishTakesNoPhoto`; `TestArchiveSetsPhotoTargetAside`; `TestTwoSavesAtOnce` (one wins, the other gets 409, never 500); `TestPhotoVersionsIsolated`; `TestPhotoVersionFrozen` (the trigger).
- [x] Build. `LockRequestsOfItem` and `SetAsideTargetsOfItem` also see photo targets; a restaurant's photo that replaces a waiting one sets its target aside as `replaced`. Events: `photo_version.created` (`version_no`, `source`, `source_asset_id`, `edited_asset_id`), `photo_version.integrity_checklist_completed` (`checklist`), `photo_version.removed` (`item_id`); `approval.recorded` accepts the target `photo_version`.
- [x] Quick checks; `make migrate`, `make rlscheck`, up, down and up again.

### Task 5: Saving and reading photos

**Model:** Sonnet 5.6, `high` (permissions, private files).
**Files:** create `internal/photos/{service,handlers,service_test}.go`; change `internal/catalog/{catalog,items,handlers}.go`, `internal/httpserver/server.go`, `openapi.yaml` (tag `photos`), the generated client; doc 03 API table.
**Interfaces — Consumes:** Task 4's functions, `media.RenditionKey`. **Produces:**

- `POST …/photos`: `{ photos: [{ item_id, replaces, asset_id }], source?, confirmed?, checklist? }`, 1 to 60 photos, 204.
- `photo` in the bodies of `POST …/items` and `POST …/items/{iid}/revisions`: `{ replaces, asset_id, original_asset_id?, source?, confirmed?, checklist? }`; absent leaves the photo alone. Text and photo are saved in one transaction.
- `photo` on each dish of the menu answer: `{ id, state, comment }` or null. No source, no link. Null for whoever may not open the picture (Staff).
- `GET …/photo-versions/{pid}/image?w=320|640|1280` (design note 10): `content.draft.edit` or, for the team, `restaurants.access_all`.
- The routes `…/photos` need `photos.approve` and `restaurants.photos.upload`; `photos.MayAdd(p authz.Principal) bool` checks every capability of design note 13, also for `photo` inside a dish's Save.

- [x] Tests first: `TestSaveManyPhotos`; `TestSaveTooManyPhotos` (61: 422); `TestDishSaveWithPhoto` (both saved; a stale text version saves neither; a stale photo saves neither); `TestDishSaveWithPhotoOnly` (unchanged text writes no new text version); `TestCreateDishWithPhoto`; `TestDishSaveWithoutPhotoLeavesIt`; `TestPhotoPermissions` (Staff and Support 403, Photographer 404, on `…/photos` and on a dish Save with `photo`); `TestMenuShowsPhotoState`; `TestStaffMenuHasNoPhoto`; `TestMenuNeverTellsTheSource`; `TestImageRedirect` (302, signed link of 15 minutes, `private, max-age=600`; another restaurant, unknown ID 404; `w=999` 422; signed out 401); `TestImageStillWorksLater` (the clock moved by one hour gives a new link); `TestNoLinkInLogs`.
- [x] Build; quick checks, contract tests included.

### Task 6: Photos in the onboarding approval

**Model:** Sonnet 5.6, `high` (approval).
**Files:** `internal/content/{onboarding,onboarding_handlers}.go`, `queries.sql`, `internal/audit/events.go`, `openapi.yaml`; docs 04 §5.3, 09 §4.6.
**Interfaces — Consumes:** `ShownPhotos`. **Produces:** `MenuDish.Photo *MenuPhoto` (`ID`, `SHA256`, `TargetID *uuid.UUID`), JSON `photo: { id, target_id }`; `ApproveOnboarding(ctx, tx, rid, id, by uuid.UUID, menu [32]byte, dietary []Seen, photos bool, now time.Time) error`, JSON `photos_confirmed`; the reads of request targets (`lockDecision`, `CurrentOnboarding`) handle `photo_version` by name, no longer as a translation; the event of a sent-back version accepts `photo_version`; the events `onboarding.sent`, `onboarding.approved` and `onboarding.changes_requested` at version 2 with `photo_count`.

- [x] Tests first: `TestSendIncludesWaitingPhotos` (one target per waiting photo, none for an approved one); `TestApprovalHashCoversPhotos` (a changed or removed photo gives another hash, and an approval with the old one answers `content_changed`); `TestApprovalNeedsThePhotoTick` (422 `photos_confirmed` `required`, nothing approved; not needed when no photo waits); `TestApprovalApprovesPhotos` (approved, `onboarding_approval`, by whom and when, approval row with its target); `TestPhotoSentBack` (comment on a photo alone; state `changes_requested`; its uploader is told; the menu cannot be sent again before the photo is replaced or removed); `TestOwnersPhotoWhileMenuWaits` (the waiting one is `superseded`, its target `replaced`, the request's counts right); `TestCancelKeepsPhotosWaiting`.
- [x] Build; quick checks; the existing onboarding tests pass, changed only where a new argument needs it.

### Task 7: Photo on the dish page, screenshot in the request

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/menu-editor/src/{uploads.ts,uploads.test.ts,PhotoField.tsx,PhotoTerms.tsx,photo.test.tsx}`, `packages/i18n/src/{en,kn,hi,ta}/{photo,upload}.ts`; change `ItemForm.tsx`, `menuApi.ts`, `useChangeRequest.tsx`, `revisionErrors.ts`, `apps/admin-dashboard/src/import/{UploadPage.tsx,importApi.ts,codes.ts}`.
**Interfaces — Produces:** `uploadFile(client, target: "menu" | "photo" | "proof", api: MenuApiKind, rid: string, file: File, on: { checking(): void; stopped(): boolean }): Promise<{ ok: true; asset: string } | { ok: false; code: string }>`, the one upload used by all four screens (moved from `UploadPage.tsx`, same waiting times); `<PhotoField api rid photo value onChange />`; `<PhotoTerms api ended value onChange />` (one tick for the restaurant; kind and checklist for the team).

- [x] Tests first: picking a file shows it at once and "checking", then ready; Save is off while a file uploads or is checked, with the reason beside it; Save sends `replaces` and the tick; without the tick the message stands at the tick and nothing is sent; remove, and undo before Save; a failed upload offers "Try again" with the same file; a HEIC file gets the message of design note 14 without an upload; 409 `photo_changed` keeps what was typed; the team sees kind, checklist and the optional second file, the restaurant does not; Staff see no field; a sent-back photo shows the comment; the request form takes a screenshot without a note; the menu upload's tests pass unchanged.
- [x] Build. `accept="image/jpeg,image/png,image/webp"`. Pictures have the alternative text "Photo of {dish}". Texts in the four languages; the restaurant's tick is "These photos show our real dishes, unchanged, and we may use them.", for one photo "This photo shows our real dish, unchanged, and we may use it."
- [x] Quick checks (Vitest, lint, typecheck, text completeness).

### Task 8: The Photos page

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/menu-editor/src/{PhotosScreen.tsx,photos.test.tsx}`; change `packages/menu-editor/src/index.ts`, the route tables of both dashboards, the restaurant page of the admin dashboard (a link beside the menu), styles.
**Interfaces — Consumes:** `uploadFile`, `PhotoTerms`, `POST …/photos`. **Produces:** `<PhotosScreen api rid />` at `/r/:rid/photos` (navigation, capability `photos.approve`) and `/restaurants/:rid/photos`.

```text
Photos                                    [Add photos]
New (3)
[img] IMG_201.jpg   Dish: [Masala Dosa     v]   [x]
[img] IMG_202.jpg   Dish: [Choose a dish   v]   [x]
[img] IMG_203.jpg   Did not upload. [Try again]  [x]
[ ] These photos show our real dishes, unchanged, and we may use them.
[Save]
Dosas
[img]  Masala Dosa        [Change]
[   ]  Ghee Roast         [Add]
```

- [x] Tests first: ten files upload at most three at a time; one that fails leaves the others; the same dish chosen twice is marked and Save is off; Save is off until every file has a dish and the tick is set, and says what is missing; more than 60 files are refused with a message; Change and Add open the file picker with the dish already chosen; after Save the new pictures show and the list "New" is empty; 409 `photo_changed` names the dish and keeps the files; a dish archived meanwhile is marked at its file; the team during a waiting approval sees the page locked; an empty menu says so.
- [x] Build at 360 px first; pictures load lazily at 320 px; leaving the page with unsaved files asks first.
- [x] Quick checks; look at the page in the app in the four languages at 360 px.

### Task 9: Photos in the approval screen

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/approvals/src/{MenuApproval.tsx,menuApproval.test.tsx}`, `apps/restaurant-dashboard/src/NoticesRoute.tsx`, `packages/i18n/src/{en,kn,hi,ta}/menu_approval.ts`.

- [x] Tests first: each dish shows its photo, or nothing where it has none; a waiting photo has its own comment box; the tick of design note 6 shows only when a photo waits; Approve without it puts the message at the tick and sends nothing; the notice shows "photo changed" with the dish and the request, and no picture.
- [x] Build; quick checks.

### Task 10: Journeys, documents, end checks

**Model:** Sonnet 5.6, `medium`.
**Files:** `e2e/journeys/{photos,onboarding-approval,languages-layout}.spec.ts`, `docs/06-implementation-plan.md` (limits), docs 02 to 05, 09, 10 where a task above left a sentence out of date.

- [x] `photos.spec.ts`, each screen with axe: the Owner adds a photo on a dish; the Owner adds three on the Photos page, one of them sideways; the picture is on the page after a reload; its image address, opened signed out, answers 401.
- [x] `onboarding-approval.spec.ts`: the team adds two photos, an original and an AI image; the Owner sends one back; the team replaces it; the Owner ticks and approves; after that the team changes a photo on a request with a screenshot, and the Owner's email says so.
- [x] Documents: 03 line of the `photography/` module; 04 §1 context table and §3 diagram, §5.4 and §5.5 (jobs and tasks leave, the states of design note 3 come in), invariants 8, 15, 23, 24, and the D-22 exception row of §6.1 with its code text (next phase); 05 the photo rule of the publish section, §3.6 and §3.10 (`photography_jobs`, `photo_tasks`, `service_records`, `founder_exceptions` marked "next phase, D-182"); 09 §4.7 and §4.9 the same; the limits above in 06.
- [x] `make check`, `make migrate`, `make rlscheck` and the touched journeys, once; results under Evidence.

**Review and close** (session on Opus 5.6, high effort): `security-reviewer` on the diff (uploads, signed links, isolation, permissions), `spec-reviewer` on the diff, `/code-review`; fixes; `make check`; then ask the founder about the pull request.

## Evidence

- Plan phase: no code, so `make check`, tests, journeys and the benchmark: not run.

### Task 1

- Tests first: the media tests did not compile (`undefined: renditions`), and `TestEncoderUsesNoSystemLibrary` fails without the build tag (`cannot load library: libwebp.so`). With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed.
- Benchmark (`BenchmarkPhotoBatch`, x86-64 Xeon 2.3 GHz, `GOMAXPROCS=1`, `GOMEMLIMIT=700MiB`, storage left out): 60 photos in 161 s (limit 300 s); peak resident memory 486,364 kB, about 498 MB (limit 813 MB). Nothing was tuned. Not measured on the arm64 server.
- arm64 release build with `-tags nodynamic`: `file` says "statically linked"; without the tag it is "dynamically linked".
- Local database: `make migrate`, `make rlscheck`; 00027 down with a dish photo and a `photo` notice stored, then up and `make rlscheck` again: passed. Its Down restores the two narrower checks `NOT VALID`, so that it deletes no row.
- `make go-lint`, `make sqlc-check`, `make go-vuln`, `make infra-check`: passed. `make check` and the journeys: not run (end of the build).

### Task 2

- Tests first, in `upload_paths_test.go`: the six new tests failed (the new paths answered 404 and were not in the contract). With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed for every package but `media`, whose worker tests read every upload on the menu path; their helper now reads on the path of the upload's purpose, and `media` passed. The upload tests of the menu are unchanged.
- A Photographer gets 404 on the dish photo and screenshot paths, as on the menu path.
- Doc 04 §6.2 needs no change: its photo rows name the capability the restaurant's path checks.
- `make go-lint`, `make sqlc-check`, `pnpm openapi:lint`, `api-client:check`, `typecheck`, `format:check`: passed. `make check` and the journeys: not run (end of the build).

### Task 3

- Tests first: with the tests only, `TestRequestNeedsNoteOrScreenshot`, `TestScreenshotMustBeChecked`, `TestScreenshotOpensForTheTeamOnly` and the extended `TestRequestEventHasNoPersonalData` failed (400, the field was unknown). With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed; the screenshot test reads the picture through the signed link.
- The picture's path ends in `/screenshot/image`: the contract linter and the client generator refuse `…/{id}/screenshot` as ambiguous with `…/uploads/{aid}`. A redirect has no 2xx answer, so the contract names a `default` problem answer.
- `make go-lint`, `make sqlc-check`, `make secrets-scan`, `pnpm openapi:lint`, `api-client:check`, `typecheck`, `test`, `format:check`: passed. `make check` and the journeys: not run (end of the build).

### Task 4

- Tests first: `photo_test.go` did not compile (`undefined: content.PhotoTerms`, `PhotoChange`, `Photo`). With the code but the old templates, the email test failed ("Masala Dosa: " with no words), and so did `TestNewTemplatesInFourLanguages` with `photo` in its list; `TestRegisteredEvents` failed until the three events were registered. With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed; `TestTwoSavesAtOnce` passed 8 times in a row.
- Choices within the design: an archived, unknown or foreign dish in a save is 422 `photos[i].item_id` `item_unknown`; 409 `photo_changed` names each stale `photos[i].replaces` and 409 `photo_original_exists` each `photos[i].item_id`, so the page can mark the dish; no photo or more than 60 is 422 `photos`; a restaurant's checklist, or a photo "as received", is `not_allowed`. The email's only link is the dashboard's, as for every change.
- Migration 00028's Down drops the versions and keeps the review targets and approvals of photos.
- A throwaway database: `make migrate`, `make rlscheck` passed; with a version, a waiting target and an approval stored, down to 27 and up again, then a new photo saved.
- `make go-lint`, `make sqlc-check`, `make secrets-scan`, `pnpm openapi:lint`, `api-client:check`, `typecheck`, `test`, `lint`, `knip`, `format:check`: passed. `make check`, `make go-vuln` (no dependency change), build and the journeys: not run (end of the build).

### Task 5

- Four review remarks on Task 4, with tests (`TestTeamPhotoNeedsTheRecordedRequest` and `TestEditedPhotoIsAnotherFile` failed first; `TestTwoSavesOfTwoDishesAtOnce` passed at once): a photo of the team after onboarding is refused without a recorded request, also behind a hide's gate; one file sent as both received and edited is 422 `original_asset_id` `duplicate`; the comment of migration 00028.
- Tests first, in `internal/photos`: the 13 tests failed (the paths were not in the contract; a dish Save with `photo` answered 400). With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed for every package but `catalog`, whose gate walk asked for the new admin route; it is listed as gated, its state fingerprint includes photos, and `catalog` and `photos` passed. With the email notifier or the team's "text left alone" rule taken out, `TestSaveManyPhotos` and `TestDishSaveWithPhotoOnly` fail.
- Choices within the design: `POST …/photos` takes no removal (422 `photos[i].asset_id` `required`); in a dish's Save `asset_id` null removes and an absent `asset_id` is 400, so that a photo is never removed by omission. With a photo and unchanged content the team's Save leaves a version that waits or was sent back as it is, with its comment; a restaurant's Save approves it, as a Save without a photo does. The photo's field errors are `photo.<field>`, `photo.item_id` for an AI image over an original. The picture of a replaced or removed version of the restaurant stays readable to those who may open pictures.
- The menu read makes one more query (8 for the 300-dish menu, counted in `TestMenuReadQueryCount`).
- `make go-lint`, `make sqlc-check`, `pnpm check`: passed. `make check`, `make go-vuln` (no dependency change) and the journeys: not run (end of the build).

### Task 6

- Tests first, in `onboarding_photo_test.go`: nine of them failed (no photo targets, no `photo` field, `photos_confirmed` refused as an unknown field, an unknown target type read as a translation). `TestApprovalWithoutWaitingPhotoNeedsNoTick` and `TestPhotoOfAnUnshownDishIsLeftOut` passed at once; the second fails when the photos of unshown dishes are noted too. With the change: `go test -race -tags nodynamic ./...` in `services/api`, with database and object storage, passed.
- Choices within the design: approving waiting photos needs `photos.approve` and `photos.rights.confirm` beside `content.approve` (403), which the Owner and a Manager hold; the menu hash covers the shown file of each photo and is unchanged for a menu without photos; a send with a commented photo on a dish the menu shows is 409 `changes_open`, as for a commented dish.
- `make go-lint`, `make sqlc-check`, `make secrets-scan`, `pnpm check`: passed. `make check`, `make go-vuln` (no dependency change) and the journeys: not run (end of the build). The approval screen sends no `photos_confirmed` until Task 9: until then a menu with waiting photos cannot be approved in the dashboard.

### Task 7

- Vitest: `uploads.test.ts` (the paths of each target, refusals, waiting) and `photo.test.tsx` (the dish page and the request's screenshot); the menu upload's tests pass unchanged.
- `scripts/quiet.sh pnpm check` passes.
- Dish page and request seen in Chromium at 360 px and 1280 px against the real server (temporary journey, not kept): upload, check, Save, saved picture, HEIC refusal, Kannada, the team's photo with a screenshot request; axe clean, no sideways scroll. Hindi and Tamil not looked at.
- Interfaces as built: `uploadFile` also answers `pages` and takes an optional `slow()`; `<PhotoField api rid dish photo value onChange error />`, `<PhotoTerms api ended value onChange count errors />`; reusable beside them: `FileField`, `PhotoPicture`, `photoTerms()`.

### Task 8

- The dish page's two remarks first, tests first: three new tests failed in `photo.test.tsx`; with the change the conflict messages end with "Do not use this file" or a new Remove, and their photo stays until a Save succeeds.
- Photos page: tests in `photos.test.tsx` written before the screen; `pnpm check` passed. Leaving asks on a reload, a closed tab and a link (`useLeaveGuard`, shared with the translation sheet); the browser's Back button is not stopped, as on that sheet.
- Seen in Chromium on the real app with a temporary journey (not committed): the restaurant's page at 360 px in English, Kannada, Hindi and Tamil and at 1280 px, with a failed file, a same-dish mark, a conflict and a Save; the team's page after onboarding, locked, then with a recorded request and a Save. axe clean, no sideways scroll, screenshots of English, the three conflicts, desktop and the team's form looked at. Tablet width: not looked at.
- Review findings fixed, tests first. Sixty 12 megapixel pictures picked at once in Chromium at 360 px (renderer and GPU processes, about 313 MB before the pick): peak 888 MB with the files shown as they are, 461 to 464 MB with small previews. Not measured on a phone.

### Task 9

- Tests first: the five new tests in `menuApproval.test.tsx` failed; with the change they pass. The test of the "photo changed" notice passed at once: the notice needed no change. `scripts/quiet.sh pnpm check` passed (one menu-editor photo test timed out in one run and passed alone and on the next run).
- The saved-photo picture moved to `@menuly/dashboard-shell`, used by the menu editor and the approval.
- Seen in Chromium on the real app with a temporary journey (not committed), with a waiting photo, an approved one and a dish without: 360 px in English, Kannada, Hindi and Tamil, and 768 and 1280 px; axe clean, no sideways scroll; the approval with the tick succeeds. The `onboarding-approval` journey passes (Chromium, both sizes).

### Task 10

- Before the journeys, tests first, on the Photos page: "Add photos", "Add" and "Change" are off while a Save is in flight; a preview is at most 320 px wide also where a browser ignores `resizeWidth`. The photo test that timed out now and then had a real cause: a file picked before the field's effects had run was taken as stopped and showed "The upload failed". A test that picks at that moment failed three runs of three; the reset is now a layout effect.
- Journeys: new `photos.spec.ts` (the Owner's dish page and Photos page with a sideways picture, 401 signed out; the team on a recorded request); `onboarding-approval` with two photos, one sent back, the tick, and a later change on a request with a screenshot; `languages-layout` with the Photos page at 360 px. `resetState()` clears the photo rows. The menu reader part of `languages-layout` now resets the provider stand-in: run without the rest of the suite it failed at 360 px.
- The team's two changes of `onboarding-approval` share one email: the journey sends it early, and a second change in the same ten minutes queues no new job. In production the job runs only after those ten minutes.
- Measured on the local database with a throwaway Go test (not committed): the onboarding approval of 300 dishes with 300 waiting photos and 300 diet ticks took 1.6 s; reading it took 0.05 s.
- After the review: the focus returns to "Add photos" after a Save (test first, it ended on the page body). `make check` passed again on the final code, and the `photos` journey 4 of 4.

### End of the build

- `make check`: passed (with the local database and object storage). The first run failed in two tests of `internal/authz`, which read the capability rows of doc 04; a row name changed by this task was put back.
- `make migrate` and `make rlscheck` on a fresh database: passed.
- Journeys `photos`, `onboarding-approval`, `menu-import`, `menu-entry`, `one-save`, `languages-layout`: 18 of 18 passed, Chromium, desktop and 360 px. Firefox and WebKit: not run here.
- A real iPhone and the real server: not tried.

### For Review and close

Each build task had its own review, and the findings are fixed. The review of the whole branch has not been done.

Choices made during the build, to confirm or change:

- A photo with unchanged text: the team's Save leaves a waiting or sent-back text alone; a restaurant's Save approves the text shown.
- Approving waiting photos also needs `photos.approve` and `photos.rights.confirm` (D-183).
- The paths `…/photo-versions/{pid}/image` and `…/change-requests/{id}/screenshot/image` differ from the first plan, because the contract linter refuses the shorter ones.
- In a dish's Save the photo's field errors start with `photo.`.

Open points:

- No screen opens the stored screenshot of a change request; only the API does.
- Menu pages and screenshots, which only the team uploads, have no limit of uploads.
- The Photos page has no single "Try all again" for many failed files, and the browser's Back button does not ask before unsaved files are lost.
- The error "object storage is not configured" is written in three places; the change request accepts `"note": null`, which the contract does not name.
- `packages/auth-ui` `auth.test.tsx` ("keeps the language and says so when it cannot be saved") failed once under load and passed alone; it is outside this task.
- Not tried: a real iPhone, a low-end Android phone with many photos, Firefox and WebKit, the arm64 server. The Kannada, Hindi and Tamil texts wait for the native speaker.

### Review and close

Reviews of the whole branch: `/code-review high`, `security-reviewer`, `spec-reviewer`. No Critical or High finding.

Fixed, test first where behaviour changes:

- **Signed links in the web server's log.** The redirect to a picture or screenshot left its whole `Location`, signature included, in Caddy's access log. The log now keeps the path only. `infra/scripts/check.sh` runs a real caddy with the instance's log filters and sends it such a redirect: it failed before the change and passes after it.
- **A photo that waits for good.** An open photo on a dish without text was left out of the onboarding approval, and nothing could approve it afterwards. The approval now supersedes it, with the event `photo_version.removed` (`TestPhotoOfAnUnshownDishIsLeftOut`, `TestPhotoWaitingOutsideTheRequest`: both expected the photo to stay open, and failed first with the new expectation).
- **Rights nothing uses.** `app_platform` has no rights on `photo_versions` and no `UPDATE` on `media_renditions` (`TestPhotoTablesGrants` failed first). 00027 and 00028 were changed in place, as they are on no other branch: a local database that already has them must be made anew.
- **The commit-time rule under concurrency:** `TestApprovedPhotoRuleUnderConcurrentSupersede`; it fails when `FOR SHARE` is taken out of the trigger.
- **Documents:** 02 FR-7.11, 03 (module exceptions, `evidence/`), 04 (§5.5, the rights row, with its code text), 05 (§3.3, §3.5, §3.6), 06, 08, 09, 10, 12 and the README, where they were out of date or still offered photography.

Answered, no change:

- `confirmed_by` of a photo saved on request is the team member who recorded it; the approval names the request with the person who asked (doc 05 §3.6).
- The hostile test files (polyglot, bomb, too many pixels) run on the menu purpose. The check is the same code for every purpose; the PDF and HEIC refusals, which differ, are tested for dish photos.
- The browser may keep the redirect for 10 minutes, also after signing out: design note 10.

Checks of these fixes: `go test -race ./...` in `services/api` with database and object storage; `make go-lint`, `make sqlc-check`, `make secrets-scan`, `make infra-check`; `make migrate` and `make rlscheck` on a fresh database; `pnpm build`, `format:check`, `openapi:lint`, `knip`; the journeys `photos`, `onboarding-approval` and `languages-layout` (12 of 12, Chromium, desktop and 360 px): passed.

"Remove photo" by the team during onboarding (D-185): the new case of `TestRemoveAndReplaceWithTwoVersions` failed first (both versions superseded) and passes; an AI image is then refused, because the original is back. Without a photo of its own on the dish, the team's Remove still takes the approved photo, and the Owner is not told before onboarding ends. The photo, onboarding and catalog tests, `make go-lint`, `api-client:check`, `openapi:lint`, `typecheck` and `format:check`: passed.

Upload limit (D-186): `TestPhotoUploadLimit`, `TestPhotoUploadLimitAtOnce` and a case of `uploads.test.ts` failed first and pass. With the lock taken out, four of eight requests at once passed where two may. Every upload asked for counts, a refused or unfinished one too. Passed: `go test -race` of `media`, `photos`, `httpserver`, `audit` and `authz`; `make go-lint`, `make sqlc-check`, `make secrets-scan`; `pnpm typecheck`, `lint`, `test`, `api-client:check`, `openapi:lint`, `format:check`, `knip`; migrations on a fresh database, 00027 and 00028 down and up again, `make rlscheck`.

Security scan (claude-security, "Scan changes", medium effort, the branch against `main`): no findings; all eight researchers returned, so there was nothing for the verification panel to judge. It reads the code and does not run it.

End of the phase, on the scanned code: the full `make check` with database and object storage passed; all journeys passed (64 of 64, Chromium, desktop and 360 px). Not run: CI, Firefox and WebKit, a real iPhone.
