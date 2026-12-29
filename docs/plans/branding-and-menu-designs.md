# Branding and menu designs: implementation plan

## Now

- **Done:** the build (Tasks 1 to 10), pushed. The founder's decisions are D-190 to D-195. `impeccable.style` is allowed in the cloud environment (2026-12-29).
- **Review and close:** done on the branch. The three reviews and the design check of the dashboards are done and their accepted findings fixed.
- **Questions for the founder:** when the Overview and Analytics pages of the brand pack are built (design note 21). Nothing waits for the answer.
- **Traps:**
  - The design archives and brand pictures are not in the repository (real names and photos). Ask the founder to attach them again only to compare looks.
  - Browser journeys without Docker: PostgreSQL 16 on port 5432, the `menuly.localhost` names in `/etc/hosts`, a Mailpit built outside the repository, Chromium only. A full run takes about 10 minutes.
  - The database tests of `make check`: PostgreSQL 17 in Docker on port 5433 and `scripts/seaweedfs.sh run`.
  - Below 900 px a journey opens the sidebar first (`sidebar()` in `e2e/lib/ui.ts`).
- **Review list:** `spec-reviewer` and `security-reviewer` (uploads, tenant isolation, picture links), both without a model; `/code-review`; Impeccable (read its skills, install at project scope with telemetry off, `critique` and `audit` on the dashboards, doc 13 §6); fixes; `make check`; documents and `docs/STATUS.md`. The pull request's text tells Session 2 that `packages/ordering` changed its look.
- **Next action:** open the pull request when the founder asks, with the evidence and the review below in its text, and delete this file in the same step (doc 13 §4). Then CI: it runs Firefox and WebKit too.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (not a subagent-driven task, CLAUDE.md). The build runs on Sonnet 5.6 at the effort of each task's **Model** line; the founder sets `/effort` first. Steps use checkbox (`- [ ]`) syntax.

**Goal:** a restaurant gets its logo, cover, slogan, description and two colours, picks one of two menu designs, and sees its own menu in it on a preview, in all its languages. Dishes can carry cooking time, spice level, how many they serve, calories, a mark and up to three "Pairs well with" dishes.

**Architecture:** branding is versioned like dish photos: an Owner's or Manager's Save is approved at once, the team's waits for the onboarding approval, and after onboarding it needs the recorded request. The new dish details join the dish's versioned content. A new package `@menuly/menu-render` draws both designs from one plain `MenuView` value; the dashboards' preview uses it now, Public menu and QR uses it later. It fetches nothing.

**Tech stack:** as today, plus self-hosted fonts from `@fontsource/*` (all OFL-1.1): `oswald`, `manrope`, `caveat`, `marcellus`, `outfit`, `great-vibes`, `noto-sans-kannada`, `noto-sans-devanagari`, `noto-sans-tamil`.

**Spec:** doc 06 §1 (row Branding and menu designs), §1.1; doc 02 E3, FR-4.15, FR-9.6, E10; doc 04 §5.2; doc 05 §3.2, §3.3, §3.6; doc 08 QR-3 to QR-5; doc 09 §4.6, §4.9; D-20, D-30, D-37, D-44, D-52, D-53, D-99, D-116, D-117, D-139, D-143, D-144, D-181, D-183, D-184; the design archives.

## Global Constraints

- The repository is public: no design archive, no picture from it, no name of the two restaurants. Tests use `E2E Cafe`, `Masala Dosa` and drawn pictures.
- **Migrations 00046 to 00048**, expand-only (D-75): `main` holds 00045. If something merges first, renumber these above the highest number on `main` (doc 06 §1.1).
- New decisions are numbered from **D-190**: the register ends at D-189.
- Capability checks by name, no new capability: change branding `branding.draft.edit` and, because an Owner's or Manager's Save approves, also `branding.approve`; the team `restaurants.branding.prepare`. Reading the preview and its pictures: `dashboard.view` or `restaurants.access_all`, so Staff and Support see the preview (doc 04 §6).
- A closed list of names in `internal/audit/events.go` refuses unknown values and rolls the Save back. Each task that adds a field, purpose, format or target type widens the list, updates doc 09 and has an integration test that finds the event.
- Lock order: restaurant row (`teamchange.Gate`), review requests, menu, categories, items, translations. The branding row is guarded by the restaurant row, taken `FOR UPDATE` (`Op{UpdatesRestaurant: true}`).
- Every new text in English, Kannada, Hindi and Tamil, emails and notices included (D-139).
- Text contrast at least 4.5:1, controls and large text at least 3:1, touch targets at least 44 px, usable at 360 px and 200 % zoom (QR-5).
- Upper case and letter-spacing only where the text is Latin (`:lang(en)`): they break Indian scripts. No fixed widths for text.
- No raw HTML injection. No image from another host.
- First-load budget of the public menu (QR-4) binds `menu-render`: a design's code and fonts load only when that design is used, an Indian script's font only when its language is shown.

## Design notes

1. **Names.** The dark design is `ember` ("Ember"), the light one `blossom` ("Blossom"). A new restaurant starts with `ember`. Both are rows of `menu_templates`.
2. **What a restaurant changes:** name, slogan, description, logo, cover, design, main colour, accent colour, effects on or off, its Google rating. Background, text colours and fonts belong to the design, so there is no font choice and no `font_key` or `template_config`.
3. **Versions** follow `photo_versions`: states `waiting`, `changes_requested`, `approved`, `superseded`; one open and one approved per restaurant; content frozen. The states listed in doc 05 for `branding_revisions` are replaced by these.
4. **Name.** `display_name` is part of the branding version. When a version is approved, the same transaction copies it to `restaurants.display_name`. The address and the QR do not change (QR-3).
5. **Translations.** One new subject `restaurant`: `name` is the restaurant's name, `description` its description, `portion` its slogan. The three fields reuse the existing columns and checks; the screens label them correctly.
6. **Ratings.** Dish stars come only from real diners, in a later task. `MenuView` has the place (`rating?`), and nothing is drawn without it. The restaurant's own rating is typed in by the Owner, Manager or team, together with the number of reviews, and always shown with the word "Google". A rating is not checked by Menuly.
7. **Marks.** A dish has no mark, `bestseller` or `top_pick`. The designs' claims "Most ordered at this table" and "Highest rated by guests" are not used: Menuly does not measure them.
8. **Slides at the top:** dishes on a valid offer, then best sellers, then top picks, each dish once, at most 6, only dishes that are available and have a photo. Without any: the cover. Without a cover: no slides. The slides move by themselves every 4.5 s, as in the design, only while effects are on and the phone does not ask for reduced motion. They stop at the first touch or focus, and a pause button is always there while they move.
9. **Categories** take the place of the designs' cuisines. A category's picture is the photo of its first dish that has one. Choosing one filters the page; "All" shows everything. The designs' colour change per cuisine is dropped, because the restaurant has one main colour.
10. **Veg only** shows dishes with a confirmed `veg` class. Egg dishes and dishes without a confirmed class are left out (D-117). **Search** looks in the dish name of the language on screen and in English, ignoring case and accents.
11. **Left to other tasks, with a place kept:** table number, Call waiter, Add, quantity and order bar (Ordering on the diner's phone); "Open, till 11 PM" (needs the opening hours of Takeaway from home); share, the privacy notice link and the tax note's final wording check (Public menu and QR; the link goes into `slots.footer`); social links (no design shows them; Public menu and QR decides with the landing page); add-ons (Paid add-ons). The heart button is not built: nothing keeps favourites. `MenuView` is only for reading; ordering controls come in through `slots`.
12. **Colour rule.** The API refuses a main colour with less than 3:1 against the design's background. Everything else is adjusted while drawing: text on a button is white, the button darkened until 4.5:1; if that takes more than 20 points of lightness, dark text on the chosen colour. Accent text is mixed towards the design's text colour until 4.5:1. White on the first design's orange is only about 2.9:1, so its default buttons come out a little darker than in the pictures.
13. **Fonts.** The pictures and videos show substitute fonts, because the design's fonts did not load when they were made. The build uses the fonts the design files name: Ember has Oswald, Manrope and Caveat; Blossom has Marcellus, Outfit and Great Vibes. Kannada, Hindi and Tamil use Noto Sans for all three roles.
14. **Preview** is behind the login (D-184), marked "Preview", and shows what a send or Save would show: each dish's open version, else its approved one.
15. **After a switch back to the release before this one** (D-75), written into doc 06 §5: an open onboarding approval that holds branding must be cancelled and sent again; a dish version made by the older release has no details from this task; a draft the older release saved has a hash that no longer matches its details. The newer release therefore compares the hash before a send or approval: on a difference it answers 409 `draft_save_again`, and the next Save writes a correct hash. Logo and cover uploads that wait for their check during the switch are removed and uploaded again.
16. **Picture formats** stay WebP with a JPEG fallback (D-30). A logo's WebP keeps its transparency; its JPEG is put on white.
17. **Approvals.** Every approval of a branding version writes an `approvals` row with the version's hash, exactly as `photoWriter.approve` does: `restaurant_approver` for an Owner's or Manager's Save and for the onboarding approval (with its review target), `menuly_on_request` with the request's id for the team after onboarding.
18. **Words.** Diet, allergen and standard price-label words come from the approved platform vocabulary (`vocab_labels`), English where a language is not approved. Only interface words live in `menu-render`; the five spice words and the two marks are interface words, checked by the native speakers with the rest (D-139).
19. **Offers in Blossom.** The design shows offers only as slides. Blossom also gets a small "Today's offers" row under the slides, so that no offer is hidden (FR-4.15).
20. **Upload guard [R]:** at most 40 logo and cover uploads per restaurant in 24 hours.

21. **Dashboard look.** The brand pack's pictures set the look of both dashboards: dark sidebar, warm page, white rounded cards, pill buttons. Screens keep today's functions. What the pictures show and Menuly has no data for yet is not built and not faked: revenue, orders and top dishes (need bills), QR scans and the scan funnel (need the public menu; dish taps are excluded by D-23), dish ratings, "Open, accepting orders", search across everything, New/Preparing/Ready columns (Kitchen screen) and table requests (Ordering on the diner's phone). Each of those tasks uses the look of the pictures.
22. **Two differences from the pictures.** White on the brand's green or orange has only 2.6:1, so text on both is Forest (5.6:1). Green and orange are never text on a light page; darker shades of them are. The wordmark is "Menuly" as in the final logo files, not "menuly." as in the pictures.

### Approaches considered

| Way | Trade-off |
|---|---|
| **One package, one `MenuView`, two design components (chosen)** | Both designs share data rules, search, filters and accessibility; each keeps its own look. The preview and the public menu cannot drift apart |
| One configurable design with settings | Less code, but the two designs differ in structure (arch and tickets, house and tray), so it would copy neither well |
| The design files' HTML as it is | Fastest start, but it injects raw HTML, has no translations and fails the contrast and size budgets |

### Design values

| | Ember | Blossom |
|---|---|---|
| Background, card | `#0d0a08`, `#1e1712` to `#251b14` | `#fbf6ec`, `#fffdf8` |
| Text, muted | `#fff3e2`, `#c9b299` | `#2e2a24`, `#7a7264` (darkened to 4.5:1 where it is text) |
| Default main, accent | `#ff6a1a`, `#e8b34b` | `#3e5c3f`, `#d97f9b` |
| Line | `rgba(255,180,110,.16)` | `rgba(62,92,63,.16)` |
| Veg, non-veg mark | `#3ecf6e`, `#ff4b3e` | from the design file |
| Slide | arch, radius `190px 190px 26px 26px`, picture 348 px high, shade to `rgba(10,5,2,.88)`, outlined word behind it | house with roof, golden outline `#ffc46b`, glass lines, the restaurant's name on the base, white panel |
| Category | picture card 106 px, radius `60px 60px 18px 18px` | pill with round picture |
| Dish card | radius 22 px, picture 104 by 118 px, radius `72px 72px 16px 16px` | white card, picture with arched top |
| Effects | glow 3.2 s, 12 embers per slide, lamps | 7 falling petals, leaf shadows, steam |
| Fixed drawing | — | blossom branch in the header |

All other measures come from the archives' CSS. Reference width: 390 px.

## File Structure

| File | Responsibility |
|---|---|
| `services/api/migrations/00046_branding.sql` | templates, branding versions, name grant, upload purposes, review and notice kinds |
| `services/api/migrations/00047_dish_details.sql` | the new dish columns and the pairs table |
| `services/api/migrations/00048_restaurant_translations.sql` | the `restaurant` translation subject |
| `services/api/internal/branding/` | validation, colour rule, versions, handlers, picture links, own `store/` |
| `services/api/internal/content/` | dish details; branding in the onboarding approval; preview read |
| `packages/menu-render/src/` | `types.ts`, `view.ts` (rules), `colours.ts`, `strings.ts`, `Menu.tsx`, `ember/`, `blossom/`, `parts/` |
| `packages/branding/src/` | the Branding page, the preview page, their API calls |
| `packages/menu-editor/src/DetailsFields.tsx` | the new fields of the dish form |
| `e2e/journeys/branding.spec.ts`, `menu-designs.spec.ts` | the journey; the locked screenshots |

## Review Focus

1. A dish without photo, description, offer or details: the card closes the gap and shows the neutral placeholder. (Tasks 6, 7)
2. A long Kannada or Tamil dish name at 360 px: it wraps and covers neither price nor picture. (Tasks 6, 7)
3. A design switched while the saved colour only suits the other background: refused with a message naming the colour, nothing saved. (Task 2)
4. Two people saving branding at the same time: the second gets a conflict and keeps what they typed. (Tasks 2, 8)
5. A "Pairs well with" dish that is archived or hidden later: it disappears from the section and the dish can still be saved. (Tasks 3, 5)

---

### Task 1: Record the decisions

**Model:** Sonnet 5.6, medium. **Files:** `docs/07-decision-register.md`, `docs/02-prd.md`, `docs/03-system-architecture.md`, `docs/04-domain-model.md`, `docs/05-database-design.md`, `docs/06-implementation-plan.md`, `docs/08-pilot-success-criteria.md`, `docs/09-pilot-observability-plan.md`, `docs/12-prerequisites-and-launch-gates.md`, `docs/STATUS.md`

- [x] **Step 1:** Add to register §1.9, each "(founder, 2026-12-28)", Confirmed:
  - **D-190 Both menu designs at once:** both are built in Branding and menu designs; the task Second menu design ends.
  - **D-191 More dish details:** cooking time, spice level, how many it serves, calories, a mark "Bestseller" or "Top pick", and up to three "Pairs well with" dishes, all optional and by the rules of the rest of the menu. The restaurant enters calories only when it knows them.
  - **D-192 Star ratings:** a dish shows only ratings real diners gave in Menuly; without one it shows none. Nobody types in a dish rating. The restaurant may enter its Google rating, shown as "Google".
  - **D-193 Paid add-ons before the first restaurant opens:** priced extras on a dish, a task of their own. It changes D-14 and the "no customization builder" of doc 02 §1.3.
  - **D-194 What a restaurant changes in a design:** main colour, accent colour, effects. Background, text colours and fonts belong to the design.
  - **D-195 Search and "Veg only" now:** in both designs from the start.
- [x] **Step 2:** Add to D-14 "Partly changed by D-193", to D-19 "Partly changed by D-195", to D-37 "Both are built in one task (D-190)". Change no other Confirmed text.
- [x] **Step 3:** Update the documents: doc 02 §1.3, §1.4 (customization options), the governed content row (no font), FR-3.1, FR-3.3, FR-3.5, FR-4.3, FR-10.8 (search, "Veg only", best sellers and top picks move out of "Later"; other filters stay later); doc 03 module list and API table; doc 04 §5.2; doc 05 the three tables; doc 06 the row of this task, the row Second menu design removed, `sd` removed from the diagram, L3 shortened, "in both designs" added to the cart and order screens of Ordering on the diner's phone, and two new rows: **Paid add-ons** (after Bills and payments and Ordering on the diner's phone; menu editor, cart, live orders, kitchen, bills, refunds) and **Diner ratings** (after Bills and payments and Ordering on the diner's phone; a rating per dish from the diner's phone after the bill is paid, one per dish and bill, shown with its number of ratings). Doc 08 line on search and featured sections; doc 12 wherever it names Second menu design. Grants, events and picture text (docs 03, 05, 09) change in the commit that builds each part.
- [x] **Step 4:** `docs/STATUS.md`: Tables and ordering merged; this task 5.5 days (estimate), 30 Dec to 4 Jan; Publishing after it, 4 to 6 Jan; the Session 1 tasks behind it move by the same days, and "Try everything" by what the spare day does not cover; Second menu design leaves 21 January, Paid add-ons (3.5 days, estimate) and Diner ratings (1 day, estimate) enter after 20 January; the spare days before 22 February are recounted. Ordering on the diner's phone now covers both designs: say so in its size. In doc 06 §1.1 this task takes 00046 to 00048 and Publishing 00049 to 00054; Paid add-ons takes 00109 to 00114 and Diner ratings 00115 to 00116 at their merge position, and every unbuilt row from 00110 on moves up by 7.
- [x] **Step 5:** `pnpm format:check`, expected: pass. Commit `docs: decisions on menu designs, dish details, ratings and add-ons`, push.

### Task 2: Branding versions, colours and the API

**Model:** Sonnet 5.6, high. **Files:** create `services/api/migrations/00046_branding.sql`, `services/api/internal/branding/{branding,colour,handlers,picture}.go`, `queries.sql`, `store/`; modify `internal/media/{uploads,validate_job,decode,renditions}.go`, `internal/teamchange/gate.go`, `internal/authz/routes.go`, `internal/audit/events.go`, `cmd/menuly/main.go`, `openapi.yaml`, `sqlc.yaml`; tests beside each.

**Interfaces — produces:**

```go
package branding

type Content struct {
    DisplayName, Slogan, Description string
    Template                         string // "ember" or "blossom"
    MainColour, AccentColour         string // "#rrggbb"; "" = the design's own
    Effects                          bool
    Logo, Cover                      *uuid.UUID
    GoogleRating                     string // "", or "1.0" to "5.0"
    GoogleReviews                    int32
}
type Revision struct { ID uuid.UUID; No int32; State string; Comment *string; Content Content; SHA256 [32]byte }
type SaveInput struct { Content Content; Replaces *uuid.UUID; Confirmed bool }

func Validate(c Content) (Content, error)
func Contrast(a, b string) float64
func Shown(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (*Revision, error) // open, else approved; nil: none
func (s *Service) Save(ctx context.Context, rid uuid.UUID, a teamchange.Actor, in SaveInput) (Revision, error)
type ReviewTarget struct{ Request, Target uuid.UUID }
func ApproveWaiting(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, t ReviewTarget, now time.Time) error
func SendBack(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, t ReviewTarget, comment string, now time.Time) error
```

Endpoints, tag `branding`, for `/api/restaurants/{rid}` and `/api/admin/restaurants/{rid}`: `GET` and `PUT /branding`; `POST /branding/uploads`, `POST /branding/uploads/{aid}/complete`, `GET /branding/uploads/{aid}`; `GET /branding/pictures/{aid}/image?width=` (302 to a link of 15 minutes, as for photos).

Table `branding_revisions`: `id`, `restaurant_id`, `revision_no`, `template_key` (references `menu_templates(key)`), `display_name` (1 to 120), `slogan_en` (≤ 60), `description_en` (≤ 600), `main_colour`, `accent_colour` (`^#[0-9a-f]{6}$`), `effects boolean`, `logo_asset_id`, `cover_asset_id` (composite keys to `media_assets`), `google_rating numeric(2,1)` (1.0 to 5.0), `google_reviews int` (≥ 1, set exactly when the rating is), `content_sha256`, `state`, `review_comment`, `confirmed_by/at/via`, `created_by`, `created_at`. `restaurants.approved_branding_revision_id` with a deferred rule like `approved_photo_rule`; `GRANT UPDATE (display_name, approved_branding_revision_id)` to `app_tenant`; the deferred rule also refuses (23514) a changed `display_name` that differs from the approved version's. RLS, grants, frozen trigger and `Down` as in migration 00028.

- [ ] **Step 1: Failing tests, content and colour** (`branding_test.go`, table-driven):
  - `Contrast("#000000", "#ffffff") == 21`, `Contrast("#ffffff", "#ff6a1a")` between 2.8 and 3.0.
  - `Validate`: empty name → `display_name: name_required`; 61 characters → `slogan: too_long`; `red` → `main_colour: colour_invalid`; `#1a1410` on `ember` and `#fff8e8` on `blossom` → `main_colour: colour_too_close`; `4.65` → `google_rating: invalid`; rating without reviews → `google_reviews: required`; `gold` → `template: unknown`; upper-case `#FF6A1A` comes back lower-case.
- [ ] **Step 2: Failing integration tests** (`service_integration_test.go`):
  - `TestOwnerSaveIsApprovedAtOnce`: state `approved`, and `restaurants.display_name` is the new name.
  - `TestTeamSaveWaitsDuringOnboarding`: `waiting`, name unchanged. `TestTeamSaveAfterOnboardingNeedsRequest`: 409 `change_request_required`; with a request `approved` and one `team_changes` row of kind `branding`.
  - `TestStaleSave`: `Replaces` not the shown version → 409 `branding_changed`, nothing written. `TestTwoSavesAtOnce`: one wins, one gets that 409.
  - `TestTemplateSwitchChecksColour` (Review Focus 3).
  - `TestPictureNeedsTick`: a new logo or cover without `Confirmed` → 422 `confirmed: required`; an asset of another purpose, restaurant or state → `logo: not_ready`.
  - `TestApprovalRow`: one `approvals` row with the version's hash for an Owner's Save (`restaurant_approver`) and for the team on a request (`menuly_on_request`, request id set), each with its `approval.recorded` event.
  - `TestNameNeedsApprovedVersion`: `app_tenant` changing `display_name` alone fails at commit. The two existing tests that expect 42501 for this update (`internal/platform/db/isolation_integration_test.go`, `internal/catalog/migration_integration_test.go`) change to this assertion; they are not removed.
  - Isolation (restaurant B → 404) for every route; permission (Staff, Photographer, Support → 403) for `PUT` and uploads, and 200 for Staff and Support on the pictures.
- [ ] **Step 3: Failing media tests:** purposes `logo` and `cover` accept JPEG, PNG, WebP and refuse PDF and HEIC; a logo with a transparent corner keeps alpha 0 there in its WebP pictures and is white there in its JPEG ones (widths 96, 192, 384); a cover gets WebP and JPEG at 640 and 1280; the 41st upload in 24 hours → 429 `branding_upload_limit`.
- [ ] **Step 4:** `make go-test`, expected: the new tests fail because the package and purposes do not exist.
- [ ] **Step 5:** Write the migration (it also widens the checks of `media_assets.purpose` and `team_changes.kind` with `branding`), then the code. `media.Rendition` pictures of a logo skip the white background that `photo` draws for WebP.
- [ ] **Step 6:** Register events `branding_revision.created` (`revision_no`, `fields_changed`) and `branding_revision.state_changed` (`from`, `to`), no text in the payload. Add `branding_revision` to the target types of `approval.recorded` and `review.changes_requested`, and `logo` and `cover` to `media.upload_requested`. Write the OpenAPI block, `make sqlc`, `pnpm api-client:generate`.
- [ ] **Step 7:** `make go-test`, `make go-lint`, `make sqlc-check`, `make migrate`, `make rlscheck`, `pnpm openapi:lint`; expected: pass. Commit `feat(branding): versions, colours, logo and cover`, push.

### Task 3: Dish details

**Model:** Sonnet 5.6, high. **Files:** create `services/api/migrations/00047_dish_details.sql`; modify `internal/content/{content,contentjson,drafts}.go`, `queries.sql`, `internal/catalog/{items,handlers}.go`, `internal/audit/events.go`, `docs/09-pilot-observability-plan.md`, `openapi.yaml`; create `packages/menu-editor/src/DetailsFields.tsx`; modify `ItemForm.tsx`, `packages/approvals/src/{RevisionDiff,MenuApproval}.tsx`, `packages/i18n/src/{en,kn,hi,ta}/item.ts`.

**Interfaces — produces** in `content.ItemContent` and, in snake case, the API's `ItemContent`:

```go
CookMinutes         int16       // 0: absent, else 1 to 240
SpiceLevel          int16       // 0: absent, else 1 to 5
ServesMin, ServesMax int16      // 0: absent, else 1 to 50, min <= max
CaloriesKcal        int32       // 0: absent, else 1 to 5000
Highlight           string      // "", "bestseller" or "top_pick"
PairsWith           []uuid.UUID // at most 3, in order
```

The API gives and takes `null` for an absent value. Spice words: 1 Mild, 2 Medium, 3 Medium-hot, 4 Hot, 5 Very hot.

- [ ] **Step 1: Failing tests.**
  - `TestHashOfOldContentUnchanged`: the hash of a content without the new values equals the hash recorded as a literal from `main` before the change. The new keys of `canonical` are therefore `omitempty`.
  - `TestHashCoversEveryDetail`: changing each new value changes the hash, and `ChangedFields` names it.
  - `Validate`: 241 minutes, spice 6, serves 4 to 2, 5001 kcal and mark `new` → `out_of_range`, `out_of_range`, `serves_order`, `out_of_range`, `highlight_invalid`; four pairs → `pairs_with: too_many`; the same dish twice → `duplicate`.
  - Integration: a pair of another restaurant or the dish itself → 422 `pairs_with[i]: item_unknown`; a pair archived later is left out of reads and does not stop a Save (Review Focus 5); an approved revision's details cannot be changed (`revision_content_immutable`).
  - `TestSaveEachDetail`: saving each new value alone succeeds and its `revision.created` and `revision.saved` events name the field.
  - `TestDraftWithForeignHash`: a draft whose stored hash does not match its content → 409 `draft_save_again` on send and approval; after a Save it can be approved.
  - A translation stays approved when only a detail changes (`SourceHash` unchanged).
- [ ] **Step 2:** `make go-test`, expected: fail.
- [ ] **Step 3:** Migration: nullable columns on `menu_item_revisions` with the ranges above, `revision_content_immutable` replaced so that it also covers them, table `menu_item_revision_pairs (restaurant_id, revision_id, position 1..3, item_id)` with composite keys, RLS and grants like the offers table. Then the Go code.
- [ ] **Step 4: Failing form tests** (`item.test.tsx`): the section "More details" is closed for a dish without details; a value typed is sent as a number, an empty one as `null`; the pair picker offers the other dishes by name and stops at three; each 422 code shows its message at its field; the calories field has the help text "Only if you know it for this dish."
- [ ] **Step 5:** Write `DetailsFields`, the texts in four languages, and the lines in the approval and comparison screens. Run `pnpm --filter @menuly/menu-editor test`, `pnpm --filter @menuly/approvals test`, `make go-test`, `make rlscheck`; expected: pass. Commit `feat(menu): cooking time, spice, serves, calories, marks and pairs`, push.

### Task 4: Translation, onboarding approval and preview data

**Model:** Sonnet 5.6, high. **Files:** create `services/api/migrations/00048_restaurant_translations.sql`; modify `internal/translation/{text,translations,decisions,languages,menu,publishable}.go`, `queries.sql`, `internal/content/{onboarding,onboarding_handlers}.go`, `internal/branding/branding.go`, `internal/audit/events.go`, `openapi.yaml`, `apps/admin-dashboard/src/translations/Sheet.tsx`, `packages/approvals/src/MenuApproval.tsx`, `apps/restaurant-dashboard/src/Notices.tsx`, texts.

**Interfaces — consumes** `branding.Shown`; **adds** `branding.ReviewTarget`, `ApproveWaiting` and `SendBack` (moved here from Task 2: they need review targets), and makes a Save that ends a waiting version drop its review target. **Produces** `translation.SubjectRestaurant = "restaurant"`; `MenuForApproval.Branding *branding.Revision` with `BrandingTarget *uuid.UUID` and `BrandingTranslations []MenuTranslation`; `func MenuPreview(ctx, tx, rid) (Preview, error)` and the handler of `GET …/branding/preview` in `content`, which imports `branding` and never the other way round; the body `MenuPreview` holds (branding, languages, categories, dishes, details, prices, offers, photo ids, translations, address locality and city, tax display, custom price labels, and the approved words for diet, allergens and standard price labels).

- [ ] **Step 1: Failing tests.**
  - Translation: limits name 180, description 900, slogan 90; a changed slogan makes its translations outdated, a changed colour does not; a team draft during onboarding returns checked translations to draft, as for a dish; approving, sending back and proposing a `restaurant` translation never takes the price-label branch; `subject_key` of the subject is the restaurant's id, so a second open translation in one language is refused.
  - `TestSendTakesBranding`, `TestApproveApprovesBranding` (state `approved`, name copied, `confirmed_via` `onboarding_approval`, an `approvals` row with the review target), `TestApprovalNeedsPictureTick` (a waiting logo or cover without the tick → 422, as for dish photos), `TestCommentOnBranding` (state `changes_requested`; sending again before a new Save → 409 `changes_open`).
  - `TestMenuHashWithoutBranding`: equal to a literal from `main`, so an approval sent before the release still works. `TestMenuHashCoversBranding`: a changed colour changes it.
  - Preview: `dietary_class` is `null` and `allergen_state` `not_provided` without a confirmation (D-117); archived and hidden dishes, hidden categories and sold-out dishes set to `hide` are missing; an offer that has ended or not started is missing; a word whose translation is not approved comes in English; isolation tests; Staff and Support 200, Photographer 403; no photo source in the body (D-119).
- [ ] **Step 2:** `make go-test`, expected: fail.
- [ ] **Step 3:** Migration: subject type added to the checks, `translations_name_length` with 180 for `restaurant`, description check 750, or 900 for `restaurant`; `subject_key` by `ALTER COLUMN … SET EXPRESSION AS (coalesce(item_id::text, category_id::text, label_text, CASE WHEN subject_type = 'restaurant' THEN restaurant_id::text END))`. Then the code: branding's `Save` and `ApproveWaiting` call `translation.MarkOutdated`, and every `switch` on the subject type gets its own `restaurant` case. `readTargets` learns `branding_revision`; the onboarding events get an optional `branding_count`.
- [ ] **Step 4:** Screens: the translation sheet shows "Restaurant" first with Name, Description and Slogan; the approval shows logo, cover, colours, texts and design (the Owner's notice and email for kind `branding` are done). Texts in four languages, with tests per screen.
- [ ] **Step 5:** `make go-test`, `make migrate`, `make rlscheck`, `pnpm test`; expected: pass. Commit `feat(branding): translations, onboarding approval and preview data`, push.

### Task 5: `menu-render`: data rules, colours and shared parts

**Model:** Sonnet 5.6, high. **Files:** create `packages/menu-render/` (`package.json`, `tsconfig.json`, `vitest.config.ts`, `src/{index,types,view,colours,strings}.ts`, `src/Menu.tsx`, `src/parts/{Price,DietMark,Spice,Facts,Placeholder,Picture,Slides,Search,LanguagePicker}.tsx`, `src/fixture.ts`).

**Interfaces — produces:**

```ts
export type Locale = "en" | "kn" | "hi" | "ta";
export type Words = Partial<Record<Locale, string>> & { en: string };
export interface Picture { src: string; srcSet?: string; width: number; height: number }
export interface DishView {
  id: string; name: Words; description?: Words; ingredients: Words[]; portion?: Words;
  photo?: Picture; available: boolean;
  diet: "veg" | "non_veg" | "egg" | null; jain: boolean; vegan: boolean;
  allergens: { state: "contains" | "none_confirmed" | "not_provided"; codes: string[] };
  prices: { id: string; label?: Words; paise: number; offerPaise?: number }[]; // empty: price on request
  cookMinutes?: number; spice?: 1 | 2 | 3 | 4 | 5; serves?: [number, number]; kcal?: number;
  highlight?: "bestseller" | "top_pick"; pairsWith: string[];
  rating?: { average: number; count: number };
}
export interface MenuView {
  template: "ember" | "blossom"; name: Words; slogan?: Words; description?: Words; place?: string;
  logo?: Picture; cover?: Picture; mainColour?: string; accentColour?: string; effects: boolean;
  google?: { rating: string; reviews: number }; languages: Locale[];
  taxDisplay: "inclusive" | "exclusive" | "not_specified";
  categories: { id: string; name: Words; dishes: DishView[] }[];
  words: { diet: Record<string, Words>; allergens: Record<string, Words> }; // approved vocabulary
}
export interface Slots { header?: ReactNode; footer?: ReactNode; dish?: (d: DishView) => ReactNode; detail?: (d: DishView) => ReactNode; bar?: ReactNode }
export function Menu(p: { view: MenuView; locale: Locale; onLocale: (l: Locale) => void; slots?: Slots; preview?: boolean }): ReactElement;

export function say(w: Words, l: Locale): { text: string; lang: Locale }; // English where the language is missing
export function slidesOf(v: MenuView): DishView[];
export function find(v: MenuView, f: { category?: string; query: string; vegOnly: boolean }, l: Locale): MenuView["categories"];
export function pairsOf(v: MenuView, d: DishView): DishView[];
export function palette(t: MenuView["template"], main?: string, accent?: string): Record<`--mr-${string}`, string>;
```

- [ ] **Step 1: Failing tests** (`view.test.ts`, `colours.test.ts`):
  - `slidesOf`: order offer, best seller, top pick; no dish twice; at most 6; no dish without photo or that is sold out.
  - `find`: `"dosa"` finds `Masala Dosa`; the Kannada name finds it in Kannada and its English name does too; accents and case ignored; `vegOnly` leaves out `egg` and `null`; empty categories are dropped.
  - `pairsOf`: an id that is not in the view is left out (Review Focus 5).
  - `palette`: for 200 colours spread over the colour wheel that pass 3:1, in both designs, button text and accent text are at least 4.5:1; the defaults keep the design's hue.
  - `strings`: every key exists in four languages.
- [ ] **Step 2:** `pnpm --filter @menuly/menu-render test`, expected: fail.
- [ ] **Step 3:** Write the rules, the colours (design note 12) and the parts. `Picture` uses `<picture>` with WebP and JPEG, `loading="lazy"` except for the first slide. `Placeholder` is a plate outline in the design's line colour, never a food picture (D-52). `Menu` loads each design with `lazy()`. Fonts are imported in the design's own CSS, one weight file per used weight.
- [ ] **Step 4: Failing, then passing part tests:** a price with an offer reads "Offer price ₹249, usual price ₹299" to a screen reader; the diet mark has a text; the pause button stops the slides; no timer runs with `effects: false` or reduced motion; the language picker shows each language in its own script and sets `lang`; no star is drawn without `rating`.
- [ ] **Step 5:** `pnpm typecheck`, `pnpm lint`, `pnpm knip`; expected: pass. Commit `feat(menu-render): menu rules, colours and shared parts`, push.

### Task 6: The Ember design

**Model:** Sonnet 5.6, high. **Files:** create `packages/menu-render/src/ember/{Ember.tsx,Detail.tsx,ember.css}`, `apps/public-menu/designs.html` with `src/designs.tsx` (a development page that draws the fixture; not part of the build), `e2e/journeys/menu-designs.spec.ts`.

Order of the page: header with logo, name, slogan and the `header` slot; place, number of categories and Google rating; slides; categories; Best sellers; Top picks; Today's offers as tickets; search and Veg only; dishes; footer with the tax note, the allergen note, the `footer` slot and "Powered by Menuly". The dish page: picture in the arch, name with diet mark, category and mark, description, facts (stars, minutes, serves, kcal), spice, prices, ingredients, allergens, portion, Pairs well with, the `detail` slot. An empty section is not drawn.

- [ ] **Step 1: Failing component tests:** the headings above in that order; the tax note follows `taxDisplay` and is absent for `not_specified`; a menu without offers has no "Today's offers"; opening a dish moves the focus to its heading, Escape and Back close it and return the focus; a bare dish (Review Focus 1) shows name, price and placeholder only.
- [ ] **Step 2: Failing browser tests** at 390 and 360 px, in all four languages: axe has no serious or critical finding; no sideways scroll; a 100-character Kannada and Tamil dish name covers nothing (Review Focus 2); touch targets at least 44 px.
- [ ] **Step 3:** Build it. Take a screenshot at 390 px, compare it with the archive's three pictures and the video, fix, repeat. Allowed differences: design notes 7 to 13.
- [ ] **Step 4:** Lock screenshots: menu top, one category, dish page, each in four languages, effects off, Chromium only (`toHaveScreenshot`, `maxDiffPixelRatio: 0.01`).
- [ ] **Step 5:** Commit `feat(menu-render): the Ember design`, push. Send the founder the screenshots beside the design's pictures.

### Task 7: The Blossom design

**Model:** Sonnet 5.6, high. **Files:** create `packages/menu-render/src/blossom/{Blossom.tsx,Detail.tsx,blossom.css,Branch.tsx,House.tsx}`; modify `e2e/journeys/menu-designs.spec.ts`.

Order of the page: wordmark row with the `header` slot; blossom branch; slogan in script, name; Google rating and place; slides in the house, with the restaurant's name on its base; a small Today's offers row (note 19); search and Veg only; categories as pills; dishes, with best sellers and top picks shown by their marks and slides, as in the design; closing blossom, category names, tax note, allergen note, the `footer` slot, "Powered by Menuly". The dish page as in Task 6, in this design's look.

- [ ] **Steps 1 to 4** as in Task 6 with the same assertions against this order, and in addition: an offer on a dish without a photo is in the Today's offers row; a restaurant name of 40 characters on the base of the house shrinks or wraps and is never cut off.
- [ ] **Step 5:** Measure both designs with a production build: JavaScript of `menu-render` with one design, and fonts for English and for each other language, gzipped. Write the figures under Evidence. If one design with English fonts takes more than 110 KB of the 300 KB, drop font weights first. Commit `feat(menu-render): the Blossom design`, push.

### Task 8: The Branding page and the preview

**Model:** Sonnet 5.6, high. **Files:** create `packages/branding/src/{index,BrandingScreen,DesignPicker,ColourField,PreviewScreen,previewView,brandingApi}.ts(x)`; modify both dashboards' `routes.tsx`, `packages/i18n/src/{en,kn,hi,ta}/branding.ts`; create `e2e/journeys/branding.spec.ts`.

**Interfaces — consumes** the API of Tasks 2 and 4 and `Menu`, `palette` of Task 5. **Produces** `previewView(body: MenuPreview, unsaved?: BrandingForm): MenuView`.

- [ ] **Step 1: Failing tests:** one Save button; the preview shows unsaved changes at once; a colour that is too close shows its message before saving, with the same limit as the API (shared cases in `packages/menu-render/src/contrast-cases.json`, read by the Go test too); a 409 keeps what was typed and offers to load the other person's version (Review Focus 4); a new picture needs the tick "These pictures are ours to use. The cover shows our own food or place."; the team sees the change-request step after onboarding; Staff and Support see the preview and not the Branding page.
- [ ] **Step 2:** `pnpm --filter @menuly/branding test`, expected: fail.
- [ ] **Step 3:** Build it. The preview is 390 px wide with the word "Preview" across it, a language picker, and a button for full screen on a phone. The design code is loaded only on these pages.
- [ ] **Step 4: Journey:** as the Owner set logo, two colours, slogan and Blossom, see them in the preview, reload, still there; switch to Kannada; as the team during onboarding prepare branding, send, approve as the Owner. axe at 360 px and desktop.
- [ ] **Step 5:** `pnpm check`, the journey, expected: pass. Commit `feat(branding): Branding page and preview`, push.

### Task 9: Menuly's brand and the new frame of both dashboards

**Model:** Sonnet 5.6, high. **Files:** create `packages/dashboard-shell/src/{tokens.css,Logo.tsx,Icon.tsx,tokens.test.ts}`; modify `ShellLayout.tsx`, `routes.ts`, `shell.css`, `packages/auth-ui/src/auth.css` and the login frame, `menu.css`, `ordering.css`, `import.css`, the static error pages, the `index.html` of all three apps, `packages/menu-render` ("Powered by Menuly"), the route tables of both dashboards.

**Interfaces — produces:** `ShellRoute` gets `navGroup?: "main" | "more"` and `icon?: IconName`; `<Logo variant="primary" | "reversed" | "icon" />`, decorative or with the name "Menuly"; CSS names `--ui-*`.

| Token | Value |
|---|---|
| `ink`, `sidebar`, `button-dark` | Forest `#0B2E1F` |
| `live`, `nav-selected` | Leaf `#12B76A`, text Forest |
| `action` | Saffron `#FF7A1A`, text Forest |
| `highlight` | Butter `#FFC24B`, text Forest |
| `page`, `surface` | `#FBFAF6`, `#FFFFFF`; Paper `#FFF8EC` on the login screens |
| Radius | card 20 px, field 12 px, button full |
| Fonts | headings Bricolage Grotesque 700 and 800; text Plus Jakarta Sans 400 to 800; the three Noto Sans fonts for Indian scripts; all self-hosted from `@fontsource` (OFL-1.1) |

- [x] **Step 1: Failing tests.** `tokens.test.ts`: every text and background pair in the table and the muted and danger texts is at least 4.5:1; no `--auth-` name and no colour value outside `tokens.css`. Shell: the navigation keeps every entry the user may see today; below 900 px it opens from a Menu button, closes on Escape and after a choice, and returns the focus; the selected entry has `aria-current`; a user with several restaurants can switch in the sidebar, with one there is no switcher.
- [x] **Step 2:** `pnpm --filter @menuly/dashboard-shell test`, expected: fail.
- [x] **Step 3:** Build it. Sidebar: logo, restaurant, main entries (Home, Live orders, Menu, Tables), then the others under "More"; account, language and log out at its foot. The logo's wordmark is drawn as outlines, because the brand files hold live text that needs the font. Favicon from `docs/brand/`.
- [x] **Step 4:** Give login, account, error and all other screens the tokens; no function changes. Look at login, home, menu, dish form, live orders and restaurants at 360 px and desktop in four languages for overflow.
- [x] **Step 5:** `pnpm check` and the languages-layout journey; expected: pass. Commit `feat(dashboards): Menuly brand and new frame`, push.

### Task 10: Menu, Tables and Live orders in the brand's layout

**Model:** Sonnet 5.6, high. **Files:** modify `packages/menu-editor/src/{MenuScreen,menu.css}` and the item row it uses, `packages/ordering/src/{Tables,OrderCard,LiveOrders}.tsx`, `ordering.css`, their tests, texts in four languages.

- [x] **Step 1: Failing tests.** Menu: a row of categories with "All" filters the dishes; each dish is a card with photo or placeholder, category, diet mark, name, description, price and a switch for available or sold out that calls today's availability action and shows its word beside it; every action of today's row is still there; the order of dishes can still be changed. Tables: a grid of tables; choosing one shows its QR and today's actions below. Live orders: order cards in the new look with the same actions in the same order.
- [x] **Step 2:** `pnpm --filter @menuly/menu-editor --filter @menuly/ordering test`, expected: the new tests fail and the old ones pass.
- [x] **Step 3:** Build it. The phone beside the Menu page is the preview of Task 8, shown from 1200 px, loaded only then.
- [x] **Step 4:** Compare with the five pictures at 1352 px width. Tell Session 2 in the pull request text that `packages/ordering` changed its look.
- [x] **Step 5:** `pnpm check` and the journeys menu-entry, quick-update, photos, tables, live-orders; expected: pass. Commit `feat(dashboards): menu, tables and live orders in the brand's layout`, push.

### End of the build, then Review and close

- [x] `scripts/quiet.sh make check`; `make migrate` and `make rlscheck` on a fresh database; the journeys branding, menu-designs, onboarding-approval, one-save, translations, photos, menu-entry, quick-update, tables, live-orders and languages-layout.
- [ ] `spec-reviewer`, `security-reviewer` (uploads, tenant isolation, picture links) and `/code-review`; fix; `make check`; update documents and `docs/STATUS.md`; the pull request when the founder asks.
- [ ] Founder's test: set logo and colours for the test restaurant on a phone, switch between both designs, look at the preview in Kannada.

## Evidence

- **Task 1:** the documents record D-190 to D-195; `pnpm format:check` and `make secrets-scan` passed.
- **Task 2:** branding versions, the colour rule, both dashboards' endpoints, logo and cover uploads, the Owner's notice and email. `make go-test`, `make go-lint`, `make sqlc-check`, `make migrate` and `make rlscheck` on PostgreSQL 17, `pnpm check` and `make secrets-scan` passed. The migration rolls back and applies again with data in place (a test). The save rules were written before their tests; removing the routes and breaking six rules one at a time each made a test fail.
- **Task 3:** the dish details in the API, the database, the dish form and the approval screens, and the refusal `draft_save_again`. `make go-test`, `make go-lint`, `make sqlc-check`, `make migrate` and `make rlscheck` on PostgreSQL 17, `pnpm check` and `make secrets-scan` passed. A version saved before the details existed keeps its hash (a test with the recorded literal).
- **Task 4:** the restaurant's name, description and slogan in the translations, branding in the onboarding approval (with a comment and the picture tick), the preview data with its pictures, and both screens. `make go-test`, `make go-lint`, `make sqlc-check`, `pnpm check` and `make secrets-scan` passed; `make migrate` and `make rlscheck` passed on PostgreSQL 17 and 16. A menu without branding keeps the hash it had before (a test with the recorded literal). The screens were not looked at in a browser yet.
- **Task 5:** the `menu-render` package: the menu's rules, both designs' colours, its words in four languages and the shared parts. Its 56 tests and `pnpm check` passed. The designs themselves only show the restaurant's name so far.
- **Task 6:** the Ember design with the dish page, a development page that draws the sample menu, and browser checks. In Chromium at 390 and 360 px in English, Kannada, Hindi and Tamil: no serious or critical axe finding, no sideways scroll, controls at least 44 px, a 100-character name covers nothing, and twelve locked pictures. `pnpm check` passed. Compared by eye with the archive's menu and dish pictures. Not run in Firefox or WebKit, and not yet with the whole journey setup.
- **Task 7:** the Blossom design, with the same browser checks for both designs (32 passed in Chromium), a check that the lit and unlit spice marks differ, and pictures compared by eye with the archive's. Weight in a production build of the development page, gzipped: the menu's code with one design about 12 KB and its styles about 6 KB (React, which the app loads anyway, apart); fonts for English 83 KB (both designs), so about 101 KB of the 300 KB. Fonts for Kannada 109 to 135 KB, Hindi 132 to 178 KB, Tamil 96 to 110 KB, in all.
- **Task 8:** `packages/branding` (15 component tests), the two dashboards' routes and links, and `e2e/journeys/branding.spec.ts`: 4 passed in Chromium at 360 px and desktop with axe. The page was looked at in the four languages at 360 and 768 px; no sideways scroll, and the only console error is the signed-out session check. Two defects the browser found and the fixes: the page scrolled 48 px sideways with the dark design (a grid column as wide as its content), and switching designs in the preview broke the light design's header because neither design's style sheet was confined to it (a test now checks every selector). `pnpm check` passed. Firefox and WebKit not run.
- **Task 9:** tokens, the sidebar frame with its Menu button, the logo, the favicons, the error pages and the mark on the menu. Every browser journey in Chromium: 102 passed, 4 failed (the first design's locked pictures: the new mark had reused the class of the veg symbol), 32 skipped. After the rename the design checks passed (32). After the last style fixes the layout, language and branding journeys passed with screenshots at 360, 768 and 1352 px in four languages (22 passed), and `pnpm check` passed. The other journeys were not run again after those style fixes. Fonts: about 110 KB for English (about 140 KB with the rupee sign); Kannada, Hindi or Tamil add 27 to 97 KB. Firefox and WebKit not run.
- **Task 10:** the Menu page (category buttons, dish cards, available switch, Up and Down per dish, the phone preview from 1200 px), the grid of tables and the order cards. `pnpm check` passed. Every browser journey in Chromium: 106 passed, 32 skipped, none failed. The three screens were looked at at 360, 768 and 1352 px. Against the brand pictures at 1352 px: no count of live dishes, no order or scan figures and no table state (design note 21).
- **End of the build:** `make check` passed (PostgreSQL 17); `make migrate` and `make rlscheck` passed on a fresh database; `pnpm audit` found nothing. Firefox and WebKit not run.

### Review

Fixed, each with a test that failed first:

- An Owner's or Manager's Save approved the team's waiting logo or cover without the tick. It now counts only approved pictures; the page gets `ticked_pictures` from the API.
- A restaurant's Save with a new logo or cover needs the two photo capabilities as well as `branding.approve`, as the onboarding approval does.
- Staff and Support could read the review comment. Reading the branding needs the capability that edits it.
- The slides' arrows and dots did not move the slides. The track's own way to a slide no longer moves the dots; a browser check covers both designs.
- Slides and cards show the price that is on offer, not always the first.
- The words for unknown allergens end with "please ask staff" (FR-4.7).
- The dish page writes the diet out, or "Diet not provided" (FR-4.6, D-117). The cards keep the symbol alone, as in the founder's pictures, with the word for screen readers.
- Best sellers, Top picks and Today's offers say "Sold out" too.
- A Save is refused while a picture's upload has failed.
- The phone beside the Menu page says that it loads or that it failed, with a retry.
- The available switch keeps the word its name starts with (WCAG 2.5.3); the badge says "Unavailable".

Not accepted:

- "The rights tick of a logo or cover is not stored" (security review). A version goes live only when every picture that was not approved before was ticked in the same request, so its approval row, with the person and the time, is the record.

Checks: the packages' unit tests, the API's branding, content and server tests on PostgreSQL 17, `make go-lint`, ESLint and types passed. In Chromium the menu designs passed (the dish page's eight locked pictures renewed after a look at them) and the Branding journey passed on a phone and a desktop.

**Design check of the dashboards** (Impeccable 4.13.22, `critique` and `audit`, in one pass by the session itself, on 30 pages at 360 and 1280 px in English; its detector on the source and, at 1280 px, on the pages). Fixed:

- "More details" on the dish form did not look like something that opens: it has an arrow.
- Buttons of the printed-menu pages were plain browser buttons; every button without a class has the outline look, and the main ones are Saffron.
- Ticks and choices were the browser's blue and 13 px on some pages; they are Forest and 20 px. File buttons match the brand.
- Fields of the ordering pages had small text, which makes an iPhone zoom in; every field has 16 px.
- On a wide screen a main button was as wide as the page; it is as wide as its words. Row buttons line up with their fields.
- "Skip to content" pushed the page down when it got the focus; it lies over the page.
- The menu preview was an empty frame until the design's code arrived; it says that it loads.
- Smaller: the light scroll bar in the sidebar, empty photo boxes, uneven group titles and gaps.

Not accepted: the glow and light of the first menu design and its edge-to-edge row (the founder's design, D-37), the font (the brand's), and a "broken image" whose address is set by code.

Full checks after the design check: every part of `make check` passed (Go lint, the Go tests on PostgreSQL 17 with file storage, `sqlc` and the secret scan in one run; `pnpm check` again after the last two fixes: the unused-file check now skips the Impeccable skill). Every journey in Chromium, phone and desktop: 107 passed, 34 skipped, 1 failed; the failed one looked for a text that the preview beside the menu now shows too. It looks in the list now and passed on both sizes. No database change since the end of the build, so `make migrate` and `make rlscheck` were not run again.

### Calls made while building

- A team change of the branding is told with the restaurant as its subject, so the notices need no new subject kind; the screen calls it "Your restaurant".
- A Photographer gets 404, not 403, on the branding routes: a team member without `restaurants.access_all` reaches no restaurant (as for photos).
- The rule that the live name is the approved version's binds the API's database role only, so a migration can still backfill names. The two tests that expected "no grant" now expect that rule.
- A "Pairs well with" dish archived later is dropped by the next Save, never refused, so it cannot stop a Save; the version keeps what was approved, and the menu read leaves it out.
- One end of "serves" alone means exactly that many.
- A version whose hash does not cover its content now answers `draft_save_again` on send back too, where it was an internal error; the older test expects the new answer.
- The design draws its own small icons instead of emoji, so it looks the same on every phone.
- "Back" on a dish page is the button on the page; the phone's back button comes with the public menu, which owns the address.
- A category card says "Dishes: 4" where the design has a line about the cuisine, which Menuly has no field for.
- A design's fonts are imported by a small module of the design, not by its CSS, so the unused-package check sees them.
- Only the subsets the menu needs are imported, and each language names one Indian font, so a page fetches no other script's file. Ember has no 800 weight. In Blossom the rupee sign comes from the phone's own font.
- `previewView` takes the restaurant's branding path as well, because the picture links need it. A text changed and not saved shows in English in every language until it is translated.
- Both pages load their code only when opened. Each design's rules start with `:where(.mr-<design>)`, which adds no weight to them.
- A picture of the menu takes its WebP widths apart from its JPEG ones.
- A restaurant has a translation subject only once it has a version of the branding.
- A new version of the branding is told to the approval and translation rules through a hook on the save, so the branding package needs nothing from the content package.
- The approval asks for the picture tick only when a logo or cover waits in it.
- A test that expected `branding_revision` to be an unknown review target now uses another unknown type.
- The units of cooking time and calories stand in the labels, because the language rules allow no word after a filled-in number.
- The comparison screen of a review request names only the paired dishes it has; others read "Another dish of the menu". The onboarding approval names all of them.

- The logo component lives in `auth-ui`, which draws the login screens, and `dashboard-shell` passes it on.
- The brand pack gives no muted, line, field-edge, link or danger colour: those in `tokens.css` were picked here, and a test checks their contrast. The link colour is a darker shade of Saffron.
- The restaurant switcher is left off the "choose a restaurant" page, which already lists them.
- The journeys open the Menu button before using a sidebar link, so a check that a link is absent still looks at the open sidebar.
- Fields and field groups get one rounded look from the frame's own style sheet, without weight, so a screen's own rule wins.
- The plan says the order of dishes "can still be changed", but no screen had a control for it: each card has Up and Down, on the endpoint that was already there.
- The switch reads "Available", as on the quick screen, and a sold-out dish has the badge "Unavailable" beside it, not "Live" or "Sold out" as in the picture.
- The phone preview stands beside the Menu page of both dashboards and is read again after each change there.
- The first table is chosen until another is tapped.
- The schedule puts Paid add-ons in Session 2 after the working version and Diner ratings in Session 1: the working version moves to about 23 January and six spare days remain.

### Proposed rule, for the founder to approve (doc 13 §8)

- Twice a style in `menu-render` reached an element it was not written for (a design sheet without its scope; a new mark with the veg symbol's class). Proposed line in `.claude/rules/frontend.md`: "After a change in `packages/menu-render`, run `menu-designs.spec.ts`; search for a new class name before using it."

### Not run

- Firefox and WebKit, in any browser check.
- A comparison of the locked pictures on CI's Chromium.
