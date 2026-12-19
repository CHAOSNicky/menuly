# T7 Catalog and fast-update fields: implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (CLAUDE.md: T7 is not a subagent-driven step). Every task runs on Sonnet 5.5 at the effort its **Model** line names (doc 13 §6.6); the founder types `/effort` before a task whose level differs from the previous one. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the Menuly team, the Owner and Managers build a restaurant's one menu (categories, items, price entries, price on request, the governed item content as drafts, dietary class with Jain-friendly and Vegan, allergens in three states), and every role with the capability changes the fast-update fields (prices, availability, unavailable display rule, item and category visibility, tax display, the restaurant's unavailable default); Staff get a mobile-first quick screen for availability and prices. Nothing is public until T11.

**Architecture:** a new Go module `catalog` owns menus, categories, items, price entries and the restaurant's two menu settings; a new module `content` owns `menu_item_revisions`, which T7 uses in the `draft` state only (create, save in place, content hash), so T8 adds submit and approval on the same rows. Every write runs in `db.InRestaurantTx` and records its event in the same transaction. Each endpoint exists twice, as in T6: in the restaurant group under a restaurant capability and in the admin group under the matching `restaurants.*` capability; the handlers are shared. The front ends share one new package `@menuly/menu-editor` (menu screen, item form, price editor, quick screen, menu settings).

**Tech stack:** as T6; no new dependency is expected. Go, `chi` v5, `pgx/v5`, `sqlc`, `goose`; React 19 + TypeScript, `react-router`, `@menuly/api-client`, `@menuly/i18n`, `@menuly/dashboard-shell`; Playwright with `@axe-core/playwright`.

**Spec:** doc 06 row T7; doc 02 §4.1, §4.2, E4 (FR-4.1 to FR-4.13 and AC), E6 FR-6.1 and FR-6.2 (the draft part); doc 03 §5 (module layout), the routes table ("Catalog", "Content"); doc 04 §1, §2, §4 items 1, 2, 5, §5.1 (`draft` only), §6.1, §6.2, §7 invariants 1, 6, 14, 17; doc 05 §1, §2, §3.2 (`unavailable_default`, `tax_display`), §3.3; doc 09 §4.5; D-14, D-15, D-16, D-41, D-41a, D-43, D-44, D-63, D-94, D-101, D-28, D-104; design note 1 below (founder, 2026-12-19).

## Global Constraints

- The repository is public: test values are placeholders (`owner@example.test`, item names such as `Masala Dosa`); no real names, emails or phone numbers.
- **One menu per restaurant (D-15 [C]):** the `menus` row is created on the first catalog write (`INSERT … ON CONFLICT DO NOTHING` on `one_default_menu`); no endpoint creates or deletes a menu.
- **Price entries (D-14, D-43 [C]):** `price_mode` `listed` has 1–6 entries, `on_request` has none; every `amount_paise > 0`; a single entry may be unlabelled; with 2–6 entries every entry has `label_code` or `label_custom`, never both. Standard labels (vocabulary `price_label`): `half`, `full`, `regular`, `large`, `plate`, `single`, `double` (shown as Half, Full, Regular, Large, Plate, Single, Double). Custom labels trimmed, 1–30 characters, shown as entered. Display-only: no customer selection anywhere.
- **Allergens (D-16 [C]):** `allergen_state` ∈ `contains`, `none_confirmed`, `not_provided` (default); codes only with `contains`, at least one then. Codes (vocabulary `allergen`, the FSSAI groups): `gluten_cereals`, `crustaceans`, `milk`, `eggs`, `fish`, `peanuts`, `tree_nuts`, `soybeans`, `sulphites`. `not_provided` is shown as "Allergen information not provided" in the dashboards, never as "none" or an empty list.
- **Dietary (D-16 [C]):** `dietary_class` ∈ `veg`, `non_veg`, `egg` or not set; `jain_friendly` and `vegan` booleans, confirmed by the restaurant only at approval (T8).
- **Fast-update fields (D-44 [C], design note 1):** price entries and price mode, availability, item unavailable display rule, item visibility, category visibility, tax display, the restaurant's unavailable default. Category names, order, moving items and creating items or categories are basic structure. Governed: everything in the revision.
- **Capabilities** (all seeded in T5, no new one): see the route table in the design notes. Every capability check is by capability, never by role name (invariant 12).
- Restaurant routes answer 404 without access, 403 without the capability, 403 `restaurant_read_only` on unsafe methods while `dashboard_access = 'read_only'` (T5 R2); admin routes use `InternalRestaurant`.
- **Optimistic concurrency (FR-4.12):** every change carries the `version` of the row it changes (category, item, draft revision, restaurant for the settings); a stale one → 409 `version_conflict` and `edit.conflict_detected`; nothing is overwritten.
- **Field errors:** 422 problem `validation` with the `errors` map (`errors["prices[1].label"] = "label_required"`), as T6 ruling 4(1); `edit.validation_failed` carries field names and codes only.
- **Restaurant scope:** every store call runs in `db.InRestaurantTx`; an ID from the request (category, item, entry, draft) that does not belong to the restaurant is 404 (or 422 inside a list), never a cross-link; composite foreign keys `(restaurant_id, id)` back it.
- Every new endpoint is in `openapi.yaml`, declared through `authz.Routes` with a rule, and every handler test checks responses with `openapitest.Check`. Every new event is registered in `internal/audit/events.go` with a closed schema; doc 09 §4.5 lists it.
- `in_published_baseline` is `false` in every T7 event (no baseline exists before T11); the field is there so T11 does not change the schemas.
- Every new dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104). Every view has loading, empty and error states; tables scroll inside `TableRegion`; journeys run axe.
- Migrations are expand-only (D-75); the T6 release stays a working switch-back target.
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu`, no AWS command, no deploy.

## Review Focus

1. **Lost updates between two editors:** Staff change a price on the quick screen while a Manager saves the same item's prices, or two people save one draft: the second gets 409 and the screen reloads that row, never a silent overwrite. Tests: Task 5 `TestStalePriceUpdateConflicts`, Task 4 `TestStaleDraftSaveConflicts`; front end `price editor reloads the row on 409`.
2. **Price entry IDs (T8 offers key on them):** editing an amount or label or reordering keeps an entry's ID; a removed entry is deleted and a new one gets a new ID; an ID of another item or restaurant in the request is refused (422 `entry_unknown`), never moved over. Test: Task 5 `TestPriceEntryIDsAreStable`, `TestForeignPriceEntryIDRefused`.
3. **References into another restaurant:** moving an item to a category of restaurant B, reordering with B's IDs, saving a draft of B's item through A's path: 404 or 422, nothing written; the same as an internal actor through the admin routes. Tests: Task 3 `TestReorderNeedsExactSet`, Task 4 `TestMoveToForeignCategoryRefused` (both as Owner and as Menuly Admin), the isolation suite with the catalog tables in its snapshot.
4. **Allergen states:** switching `contains` to `not_provided` or `none_confirmed` clears the codes; `contains` with no code is 422; the item form and quick screen never render `not_provided` as "none". Tests: Task 2 `TestValidateContentAllergens`, Task 7 `not provided is never shown as none`.
5. **Rupee input:** `120`, `120.5`, `120.50` → 12000, 12050, 12050 paise; `0`, `-5`, `1.234`, `1,200`, `₹120`, empty, over ₹10,00,000 → a field error, never a wrong amount. Tests: Task 7 `parseRupees` table, Go `TestValidatePrices` (amount bounds).

---

## Design notes

Decision of the founder in the plan phase (2026-12-19):

1. **Category visibility is a fast-update field**, like item visibility (D-44): hiding or showing a category reaches the public menu by a fast update (from T11), held by the Owner and Managers (`catalog.visibility.update`) and the Platform Owner and Menuly Admin (`restaurants.visibility.update`), not Staff. Recorded in the register as D-106 (Task 3), and in doc 02 §4.2, doc 04 §2 ("Fast-update field") and doc 05 §3.3.

Calls made in the plan **[R]** (the founder may override):

- **Drafts in T7, approval in T8:** `menu_item_revisions` is created whole (doc 05 §3.3, plus `version int NOT NULL DEFAULT 1` for concurrency, whose value after a save is `save_seq` in `revision.saved`, and `editors uuid[] NOT NULL DEFAULT '{}'`, every user who saved the revision, appended once per user, so T8 can refuse an on-behalf approval by an editor of the revision, D-101, invariant 7), with the open-draft index and the trigger `revision_content_immutable`, which compares `OLD.state`: when `OLD.state <> 'draft'`, no content column, offer row or `editors` changes, so one UPDATE cannot change content while leaving `draft`. T7 writes only `draft` rows. `POST …/items/{iid}/revisions` accepts `action: "save_draft"` only (doc 03 routes table; T8 adds `save_and_approve`). With an open draft the request must carry its `draft_id` and `version`, and the draft is saved in place (`revision.saved`); with none, a new revision is created with `revision_no = max + 1` and `based_on_revision_id = menu_items.approved_revision_id` (`revision.created {revision_no, based_on_revision_id, fields_present, provenance}`). Both paths first lock the item row (`SELECT … FOR UPDATE` on `menu_items`), so two first saves run one after the other: the second sees the new draft and, without its `draft_id`, gets 409 `version_conflict`; a unique violation on `one_open_draft_per_item` or `(item_id, revision_no)` also maps to 409, never a 500. In T7 an item without an open draft exists only in test setup (T8's approval makes them). Offers (`menu_item_revision_offers`, validity dates) are created by T8.
- **Jain-friendly and Vegan in a draft:** anyone who edits drafts may propose them; the restaurant's confirmation is the Owner's or Manager's approval of the revision in T8 (D-16), so `content.dietary_attributes.set` and `restaurants.dietary_attributes.set` are not used in T7. Both need `dietary_class = veg` (422 `dietary_conflict`); `vegan` with `contains` `milk` or `eggs` is 422 `vegan_conflict`.
- **Content hash:** `content_sha256` = SHA-256 of the canonical JSON of `{name_en, description_en, ingredients_en, portion_en, dietary_class, jain_friendly, vegan, allergen_state, allergen_codes (sorted), offers: [] , offer_valid_from: null, offer_valid_to: null}` with keys sorted, no insignificant whitespace, absent optional text as `null`. Offers are in the form now so T8 does not change the hash of an offer-less revision. Recomputed on every save.
- **Content limits:** `name_en` trimmed 1–100; `description_en` ≤ 500; `portion_en` ≤ 80; `ingredients_en` ≤ 30 entries, each trimmed 1–60, no duplicates (case-insensitive); no control characters in any text. Category `name_en` trimmed 1–80. Amount ≤ 1,00,00,000 paise (₹10,00,000) as a typing guard. Custom labels unique per item (case-insensitive, also against the English text of a standard label: 422 `label_duplicate`).
- **Provenance (FR-4.8):** each saved field records `team_entered` (internal actor) or `restaurant_provided` (restaurant actor) in `provenance`; unchanged fields keep theirs.
- **Item visibility** on an item that is not yet published uses the same capability as on a published one; there is no separate path.
- **Archive (FR-4.13):** item archive at any time (its open draft stays; archived items are excluded from every read); category archive only when it has no unarchived item (409 `category_not_empty`). No unarchive in T7.
- **Order:** a new category or item goes to the end (`max(sort_order) + 1`); `PUT …/categories/order` and `PUT …/categories/{cid}/items/order` take the full list of IDs, which must equal the current unarchived set (409 `order_stale` otherwise), and record one `category.reordered {moved_count}` for categories, or one `item.structure_updated {changes: ["order"]}` for each item whose position changed.
- **Moving an item** (`PATCH …/items/{iid} {category_id, version}`) puts it at the end of the target category.
- **Menu settings:** `restaurants.unavailable_default` and `restaurants.tax_display` are added (doc 05 §3.2), with `UPDATE` grants for `app_tenant` on those two columns only; their changes bump `restaurants.version`. Events `restaurant.tax_display_changed {from, to}` and the new `restaurant.unavailable_default_changed {from, to}`. The restaurant-wide unavailable default is held under `catalog.unavailable_rule.update` (Staff included) and `restaurants.unavailable_rule.update`, because it is the default of the item rule Staff already change (D-41); doc 04 §6.2 has no row for it, so this is **[R]** and the founder may restrict it to `catalog.tax_display.update` holders.
- **Vocabularies:** `vocab_terms` and `vocab_labels` (doc 05 §3.3), platform data without RLS, seeded with `dietary`, `allergen` and `price_label` and their English labels; Kannada, Hindi and Tamil public labels arrive with translations (T8a). The dashboards show the labels from `@menuly/i18n` (English and Kannada); a Go test checks that the OpenAPI enums, the Go code lists and the seeded terms are the same sets.
- **Events (doc 09 §4.5):** `category.created {fields_changed: ["name"]}`, `category.updated {fields_changed}` (name, visibility), `category.archived {fields_changed: []}`, `category.reordered`, `item.created {category_id, price_mode, created_via: "manual"}` (no `item.prices_updated` at creation: UP-3 and UP-4 count changes, not first prices), `item.prices_updated {before, after, price_mode_before, price_mode_after, in_published_baseline}` (label = the code or the custom text), `item.availability_updated {from, to, unavailable_display, in_published_baseline}` (also for an unavailable display rule change, with `from = to`; doc 09 §4.5 says so), `item.structure_updated {changes}` (category, order, visibility), `item.archived`, `revision.created {revision_no, based_on_revision_id, fields_present, provenance}`, `revision.saved {save_seq, fields_changed}` (`save_seq` = the revision's `version` after the save), `revision.allergen_state_set {state, codes_count}` (when the state or codes change), `edit.conflict_detected`, `edit.validation_failed` (class B).
- **Module boundaries (doc 03 §5: a module queries only its own tables):** `catalog` owns `menus`, `menu_categories`, `menu_items`, `menu_item_price_entries` and the vocabularies; `content` owns `menu_item_revisions` with its own `queries.sql` and `store/`; `tenancy` owns `restaurants`, so the two menu settings are read and written by `tenancy` functions that take the caller's `pgx.Tx`. `catalog` imports `content` and `tenancy`, never the reverse; `content` defines its own `content.Editor{UserID uuid.UUID; Internal bool}` and `catalog.Actor` converts to it. One transaction (`db.InRestaurantTx`, opened by `catalog`) is passed as `pgx.Tx` to the `content` and `tenancy` functions.
- **One read for the dashboards:** `GET …/menu` returns settings, unarchived categories in order, each with its unarchived items in order, each with prices, fast-update fields, `version` and its open draft (`revision_id`, `revision_no`, `version`, `content`, `provenance`) or `null`; five queries (settings, categories, items, entries, drafts), no N+1 (300 items, doc 08 QR-4).

**Routes** (paths relative to `/api/restaurants/{rid}` in the app group and `/api/admin/restaurants/{rid}` in the admin group):

| Method and path | Restaurant capability | Internal capability |
|---|---|---|
| `GET /menu` | `dashboard.view` | `restaurants.access_all` |
| `POST /categories`, `PATCH /categories/{cid}` (name), `PUT /categories/order`, `POST /categories/{cid}/archive` | `catalog.structure.manage` | `restaurants.draft.edit` |
| `PUT /categories/{cid}/visibility` | `catalog.visibility.update` | `restaurants.visibility.update` |
| `POST /items` (structure, prices and first draft) | `catalog.item.create` + `content.draft.edit` (handler) | `restaurants.draft.edit` |
| `PATCH /items/{iid}` (category), `PUT /categories/{cid}/items/order`, `POST /items/{iid}/archive` | `catalog.structure.manage` | `restaurants.draft.edit` |
| `POST /items/{iid}/revisions` (`save_draft`) | `content.draft.edit` | `restaurants.draft.edit` |
| `PUT /items/{iid}/prices` | `catalog.price.update` | `restaurants.price.update` |
| `PATCH /items/{iid}/availability` | `catalog.availability.update` | `restaurants.availability.update` |
| `PUT /items/{iid}/unavailable-display` | `catalog.unavailable_rule.update` | `restaurants.unavailable_rule.update` |
| `PUT /items/{iid}/visibility` | `catalog.visibility.update` | `restaurants.visibility.update` |
| `PUT /menu-settings/tax-display` | `catalog.tax_display.update` | `restaurants.tax_display.update` |
| `PUT /menu-settings/unavailable-default` | `catalog.unavailable_rule.update` | `restaurants.unavailable_rule.update` |

**Screens:** restaurant dashboard `/r/:rid/menu` (guarded by `content.draft.edit`: Owner and Manager; doc 03 §13: Staff see only the availability and price screen), `/r/:rid/menu/items/new`, `/r/:rid/menu/items/:iid`, `/r/:rid/quick` (every role; Staff's Home links here first), `/r/:rid/menu/settings`. Admin dashboard `/restaurants/:rid/menu`, `…/menu/items/new`, `…/menu/items/:iid`, `…/quick`, `…/menu/settings`, linked from the restaurant page. The item form has one button, "Save as Draft", and shows "Draft, not yet approved" until T8. The quick screen: one row per item, grouped by category, with name, an availability switch, the prices with "Edit prices" opening the shared price editor inline, and, when unavailable, the display rule (restaurant default, hide, show as unavailable); usable at 360 px. Each control is shown only with its capability (`holds`); the server checks every request.

## File structure

```text
services/api/migrations/00009_catalog.sql            # tables, vocab seed, triggers, restaurant columns, RLS, grants
services/api/internal/catalog/                       # validate.go, catalog.go (service), handlers.go, queries.sql, store/
services/api/internal/content/                       # content.go (ItemContent, Validate, Hash), drafts.go, queries.sql, store/
services/api/internal/httpserver/server.go           # catalogRoutes, adminCatalogRoutes
services/api/internal/audit/events.go
services/api/cmd/menuly/seed.go                      # e2e menu for E2E Cafe
services/api/openapi/openapi.yaml
packages/menu-editor/                                # MenuScreen, ItemForm, PriceEditor, AllergenField, QuickScreen, MenuSettings, menuApi, rupees
apps/restaurant-dashboard/src/routes.tsx, RestaurantHome.tsx
apps/admin-dashboard/src/routes.tsx, restaurants/Detail.tsx
packages/i18n/src/en.ts, kn.ts
e2e/journeys/{menu-entry,quick-update}.spec.ts, e2e/lib/db.ts
docs 02, 03, 04, 05, 06, 07 (D-106), 09
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1–2, **B** Tasks 3–5, **C** Tasks 6–7, **D** Tasks 8–10, then the build-phase end checks.

### Task 1: Catalog migration

**Model:** Sonnet 5.5, `high` (RLS, triggers and grants).

**Files:** Create `services/api/migrations/00009_catalog.sql`, `services/api/internal/catalog/migration_integration_test.go`. Modify `services/api/internal/authz/access_test.go` (`snapshot()` adds `menus`, `menu_categories`, `menu_items`, `menu_item_price_entries`, `menu_item_revisions` of restaurant B), doc 05 §2 (the catalog tables have no `internal_read`), §3.2 (built columns), §3.3 (`version`, `editors`, the immutability rule, category visibility note, built tables).

**Interfaces:** Produces (SQL): doc 05 §3.3 `menus`, `menu_categories`, `menu_items` (without the `approved_photo_version_id` foreign key: T9), `menu_item_price_entries`, `vocab_terms`, `vocab_labels`, `menu_item_revisions` (+ `version`), the `approved_revision_id` foreign key; seed of the three vocabularies with English labels; deferred constraint trigger `price_entries_rule` (on `menu_items` and `menu_item_price_entries`, raising `price_entries_count` or `price_entries_label`); trigger `revision_content_immutable`; `restaurants.unavailable_default`, `restaurants.tax_display`; RLS enabled and forced with `tenant_isolation`, `migrator_all` and `readonly_read` on every tenant table, and **no** `internal_read`: the admin routes open `db.InRestaurantTx` with the restaurant, never with `app.internal_access`, so a lookup by ID can never see another restaurant (doc 05 §2); grants to `app_tenant` and `app_platform` (the seed): `SELECT, INSERT, UPDATE` on the catalog and revision tables, `DELETE` on `menu_item_price_entries` only; `UPDATE (unavailable_default, tax_display)` on `restaurants` to `app_tenant`; `SELECT` on every new table to `app_readonly`; `SELECT` on the vocabularies to `app_tenant`, `app_platform`, `app_readonly`. Indexes: doc 05's, plus `menu_categories (restaurant_id, menu_id, sort_order) WHERE archived_at IS NULL`.

- [ ] **Step 1: failing tests.**
  - `TestCatalogIsolation`: a tenant transaction for B reads and writes none of A's categories, items, entries or revisions.
  - `TestPriceEntriesRuleTrigger`: at commit, `listed` with 0 or 7 entries fails; `on_request` with one fails; two entries with one unlabelled fails; a single unlabelled entry passes; `label_code` and `label_custom` together fail; `amount_paise = 0` fails.
  - `TestRevisionContentImmutableAfterDraft`: updating `name_en` or `editors` of a row whose state is not `draft` fails (state set by `app_migrator` in the test); one UPDATE that sets `state` and `name_en` together on a draft fails; a draft updates.
  - `TestNoInternalReadOnCatalog`: a tenant transaction with only `app.user_id` and `app.internal_access = 'all_restaurants'` reads no catalog row.
  - `TestOneOpenDraftPerItem`, `TestAllergenCodesOnlyWithContains` (the table check).
  - `TestVocabSeed`: allergen codes equal the nine FSSAI codes of the Global Constraints, price labels the seven, dietary the three.
  - `TestTenantMenuSettingsGrants`: `app_tenant` updates `tax_display` and `unavailable_default`, still not `status` or `display_name`.
- [ ] **Step 2–3:** write the migration → `make migrate`, `make rlscheck`, the tests PASS.
- [ ] **Step 4:** `make check`; commit `feat(db): catalog, price entries, vocabularies and item revisions (D-14, D-16, D-43)`; push.

### Task 2: Catalog and content rules (pure Go)

**Model:** Sonnet 5.5, `high` (money and the canonical hash are new code, doc 13 §6.6).

**Files:** Create `services/api/internal/catalog/validate.go`, `validate_test.go`, `services/api/internal/content/content.go`, `content_test.go`, `vocab_test.go` (integration).

**Interfaces:** Produces:
- `catalog.PriceEntry{ID *uuid.UUID; LabelCode, LabelCustom string; AmountPaise int64}`; `catalog.ValidatePrices(mode string, entries []PriceEntry) ([]PriceEntry, error)` (trims, returns `*apperr.Error` with field codes `price_mode_invalid`, `entries_count`, `amount_invalid`, `label_required`, `label_both`, `label_unknown`, `label_invalid`, `label_duplicate`); `catalog.PriceLabelCodes`, `catalog.ValidateCategoryName(string) (string, error)`.
- `content.ItemContent{NameEN, DescriptionEN, PortionEN string; IngredientsEN []string; DietaryClass string; JainFriendly, Vegan bool; AllergenState string; AllergenCodes []string}`; `content.Validate(ItemContent) (ItemContent, error)` (normalized; codes `name_required`, `too_long`, `ingredient_invalid`, `ingredient_duplicate`, `dietary_invalid`, `dietary_conflict`, `vegan_conflict`, `allergen_state_invalid`, `allergen_codes_required`, `allergen_codes_not_allowed`, `allergen_unknown`, `control_character`); `content.Hash(ItemContent) [32]byte`; `content.ChangedFields(a, b ItemContent) []string`; `content.AllergenCodes`, `content.DietaryClasses`.
- [ ] **Step 1: failing tests.** `TestValidatePrices` (table: each rule of the Global Constraints and the calls, entry IDs kept, ₹10,00,000 bound); `TestValidateContentAllergens` (contains→codes required; none_confirmed and not_provided with codes refused; codes sorted and de-duplicated); `TestValidateContent` (limits, trimming, dietary conflicts); `TestHashCanonical` (field order and code order do not change the hash; a golden hex for one fixed content, kept in the test so T8 sees any change); `TestVocabListsMatch` (integration: Go lists = seeded terms = OpenAPI enums); `FuzzValidatePrices`, `FuzzValidateContent`.
- [ ] **Step 2–3:** implement → `go test -race ./internal/catalog/... ./internal/content/...` PASS; fuzz 15 s each clean.
- [ ] **Step 4:** commit `feat(api): price entry and item content rules (D-16, D-43)`; push.

### Task 3: Categories and the menu read

**Model:** Sonnet 5.5, `high` (first catalog routes in both groups, capabilities, isolation).

**Files:** Create `services/api/internal/catalog/catalog.go`, `handlers.go`, `queries.sql`, `store/`, `catalog_integration_test.go`, `handlers_test.go`. Modify `httpserver/server.go`, `openapi.yaml`, `audit/events.go`, `authz/capabilities.go` (the `MatrixRow` of `catalog.visibility.update` and `restaurants.visibility.update`, kept equal to the doc 04 rows), doc 07 (D-106), doc 02 §4.2, doc 04 §2, §6.1 (the fast-update row names category visibility), §6.2 (the row "Hide or show items already in the published baseline" also names categories), §7 invariant 5 (hidden categories), doc 09 §4.5, doc 03 routes table (category and menu routes).

**Interfaces:**
- Consumes: `ValidateCategoryName` (Task 2), `db.InRestaurantTx`.
- Produces `catalog.Service{Pool *pgxpool.Pool; Now func() time.Time}` and `catalog.Actor{UserID uuid.UUID; Internal bool}` with `Menu(ctx, rid uuid.UUID, a Actor) (Menu, error)`, `CreateCategory(ctx, rid, a, name string) (Category, error)`, `RenameCategory(ctx, rid, cid, a, name string, version int32) (int32, error)`, `SetCategoryVisibility(ctx, rid, cid, a, visibility string, version int32) (int32, error)`, `ReorderCategories(ctx, rid, a, ids []uuid.UUID) error`, `ArchiveCategory(ctx, rid, cid, a, version int32) error`; `catalog.Handlers{Service *Service}` with one method per route; `catalogRoutes(rs, h)` and `adminCatalogRoutes(rs, h)` in `server.go` per the route table (the item and fast-update rows are added by Tasks 4–5).
- [ ] **Step 1: failing tests.** `TestCreateAndRenameCategory` (end placement, events, menu row created once under concurrency of 5 first writes); `TestCategoryVisibilityIsFastUpdate` (Owner, Manager, Menuly Admin allowed; Staff, Support → 403; `category.updated {fields_changed: ["visibility"]}`); `TestReorderNeedsExactSet` (a missing, extra or B's ID → 409 `order_stale`); `TestArchiveCategoryNeedsNoItems`; `TestStaleCategoryRenameConflicts`; `TestMenuReadForEveryRole` (Staff 200; user of B → 404); `TestReadOnlyRestaurantRefusesCatalogWrites`; the permission and isolation suites include the new routes.
- [ ] **Step 2–4:** PASS; `make go-lint`; sqlc; `pnpm openapi:lint`; record D-106 and the doc changes.
- [ ] **Step 5:** commit `feat(api): categories and the menu read (D-15, D-44, D-106)`; push.

### Task 4: Items and drafts

**Model:** Sonnet 5.5, `high` (drafts, content hash and cross-restaurant references).

**Files:** Create `services/api/internal/content/drafts.go`, `queries.sql`, `store/`, `drafts_integration_test.go`; `services/api/internal/catalog/items.go`, `items_integration_test.go`. Modify `catalog/handlers.go`, `server.go`, `openapi.yaml`, `audit/events.go`, doc 09 §4.5, doc 03 routes table (item and revision routes).

**Interfaces:**
- Consumes: `ValidatePrices`, `content.Validate`, `content.Hash`, `ChangedFields` (Task 2), `catalog.Service` (Task 3).
- Produces `content.Drafts` functions used inside a catalog transaction: `content.CreateDraft(ctx, tx pgx.Tx, rid, item uuid.UUID, e Editor, c ItemContent, basedOn *uuid.UUID) (Draft, error)`, `content.SaveDraft(ctx, tx pgx.Tx, rid, item uuid.UUID, e Editor, draftID uuid.UUID, version int32, c ItemContent) (Draft, error)`, `content.OpenDrafts(ctx, tx pgx.Tx, rid uuid.UUID) (map[uuid.UUID]Draft, error)` (keyed by item); `content.Draft{ID uuid.UUID; RevisionNo, Version int32; Content ItemContent; Provenance map[string]string; Editors []uuid.UUID; SHA256 [32]byte}`. The caller holds the item row lock. Service methods: `CreateItem(ctx, rid, a, in ItemInput) (Item, error)` with `ItemInput{CategoryID uuid.UUID; PriceMode string; Prices []PriceEntry; Content content.ItemContent}`; `MoveItem(ctx, rid, iid, a, category uuid.UUID, version int32) (int32, error)`; `ReorderItems(ctx, rid, cid, a, ids []uuid.UUID) error`; `ArchiveItem(ctx, rid, iid, a, version int32) error`; `SaveItemDraft(ctx, rid, iid, a, in DraftInput) (content.Draft, error)` with `DraftInput{DraftID *uuid.UUID; Version int32; Content content.ItemContent}`.
- [ ] **Step 1: failing tests.** `TestCreateItem` (item, entries, revision 1 `draft`, hash stored, provenance per actor kind, events `item.created`, `revision.created`, `revision.allergen_state_set`); `TestCreateItemNeedsBothCapabilities` (a test role with `catalog.item.create` only → 403); `TestSaveDraftInPlaceAndNew` (open draft saved in place, `version` + 1, `revision.saved` lists only changed fields; with no open draft a new revision with `revision_no` 2 and `based_on_revision_id` null); `TestStaleDraftSaveConflicts` (stale version or another draft's ID → 409, `edit.conflict_detected`); `TestDraftRecordsEveryEditor` (Owner creates, Menuly Admin saves: `editors` holds both once, in order); `TestConcurrentFirstDraftSaves` (setup discards the draft as `app_migrator`; 5 parallel saves without `draft_id` → one 200, four 409, no 500); `TestSaveAndApproveNotOffered` (`action: "save_and_approve"` → 422); `TestMoveToForeignCategoryRefused`; `TestReorderItemsNeedsExactSet`; `TestArchivedItemLeavesMenuRead`; `TestStaffCannotEditGovernedContent` (Staff and Support → 403 on create, revisions, move, archive); `TestMenuReadQueryCount` (300 items: 5 queries). `TestVocabListsMatch` gains the OpenAPI enums of dietary class and allergen codes.
- [ ] **Step 2–4:** PASS; lint; sqlc; OpenAPI lint.
- [ ] **Step 5:** commit `feat(api): items and governed content drafts (D-10, D-14, D-16)`; push.

### Task 5: Fast-update fields

**Model:** Sonnet 5.5, `high` (concurrency and stable price entry IDs).

**Files:** Create `services/api/internal/catalog/fastupdate.go`, `fastupdate_integration_test.go`, `services/api/internal/tenancy/menusettings.go`. Modify `catalog/handlers.go`, `tenancy/queries.sql`, `tenancy/store/`, `server.go`, `openapi.yaml`, `audit/events.go`, doc 09 §4.5 (`restaurant.unavailable_default_changed`; `item.availability_updated` for a display rule change), doc 03 routes table (fast-update routes).

**Interfaces:** Consumes Task 3–4. Produces `UpdatePrices(ctx, rid, iid, a, mode string, entries []PriceEntry, version int32) (Item, error)` (entries with an ID update in place, without an ID insert, missing ones delete, in one transaction, the deferred trigger as the last guard); `SetAvailability(ctx, rid, iid, a, availability string, version int32) (int32, error)`; `SetUnavailableDisplay(ctx, rid, iid, a, rule *string, version int32) (int32, error)` (null = restaurant default); `SetItemVisibility(ctx, rid, iid, a, visibility string, version int32) (int32, error)`; `SetTaxDisplay(ctx, rid, a, value string, version int32) (int32, error)`; `SetUnavailableDefault(ctx, rid, a, value string, version int32) (int32, error)`; in `tenancy`: `MenuSettings(ctx, tx pgx.Tx, rid uuid.UUID) (Settings, error)`, `SetTaxDisplay(ctx, tx pgx.Tx, rid uuid.UUID, value string, version int32) (from string, newVersion int32, err error)`, `SetUnavailableDefault` likewise (`Settings{TaxDisplay, UnavailableDefault string; Version int32}`; Task 3's menu read uses `MenuSettings`).
- [ ] **Step 1: failing tests.** `TestStaffUpdatesPricesAndAvailability` (Staff, Owner, Manager, Support through admin, Menuly Admin: 200; Photographer → 404, no `restaurants.access_all`); `TestPriceEntryIDsAreStable`; `TestForeignPriceEntryIDRefused`; `TestSwitchToPriceOnRequestRemovesEntries`; `TestStalePriceUpdateConflicts`; `TestPricesEventBeforeAfter` (labels as code or custom text, `in_published_baseline: false`); `TestUnavailableDisplayRule` (Staff allowed; null back to default; event); `TestItemVisibilityNotForStaff`; `TestTaxDisplayAndUnavailableDefault` (Staff → 403 for tax display, allowed for the default per `catalog.unavailable_rule.update`; events); `TestFastUpdateLeavesDraftUntouched` (a price change does not change the open draft's hash or version). `TestVocabListsMatch` gains the OpenAPI enum of the price labels.
- [ ] **Step 2–4:** PASS; lint; OpenAPI lint; `make check`.
- [ ] **Step 5:** commit `feat(api): fast-update fields for prices, availability, visibility and tax display (D-44, D-63, D-106)`; push.

### Task 6: Seed data

**Model:** Sonnet 5.5, `medium` (extends the existing seed).

**Files:** Modify `services/api/cmd/menuly/seed.go`, `seed_test.go`.

**Interfaces:** Produces for E2E Cafe: categories `Breakfast` and `Beverages`; items `Masala Dosa` (two entries, Half ₹60 and Full ₹100, veg, `contains` `milk`), `Filter Coffee` (one unlabelled ₹30, `none_confirmed`), `Chef's Special` (`on_request`, `not_provided`), each with a draft revision; idempotent.
- [ ] **Step 1: failing test.** `TestSeedIdempotent` extended: the categories, items, entries and one draft per item exist once after two runs.
- [ ] **Step 2–3:** PASS; commit `feat(api): seed an e2e menu`; push.

### Task 7: `@menuly/menu-editor`: menu screen, item form, price editor

**Model:** Sonnet 5.5, `high` (a new package and the money input).

**Files:** Create `packages/menu-editor/{package.json,tsconfig.json,src/index.ts,src/menuApi.ts,src/rupees.ts,src/MenuScreen.tsx,src/ItemForm.tsx,src/PriceEditor.tsx,src/AllergenField.tsx,src/rupees.test.ts,src/menu.test.tsx,src/item.test.tsx,src/prices.test.tsx}`. Modify `packages/api-client` (regenerate), `packages/i18n/src/en.ts`, `kn.ts` (keys `menu.*`, `item.*`, `prices.*`, `allergen.*`, `dietary.*`, `label.*`), knip config.

**Interfaces:** Consumes the Task 3–5 endpoints. Produces `parseRupees(s: string): {paise: number} | {error: "invalid" | "zero" | "too_large"}`, `formatRupees(paise: number): string`; `menuApi(api: "restaurant" | "admin", rid: string)` returning typed calls for every route; `<MenuScreen rid api />`, `<ItemForm rid api itemId? />`, `<PriceEditor value onSave />` (also used by Task 8), `<AllergenField value onChange />`.
- [ ] **Step 1: failing tests.** `parseRupees` table (Review Focus 5); `menu screen lists categories and items in order`, `adds, renames, reorders (buttons, keyboard reachable), hides and archives a category`, `controls follow capabilities` (Staff sees no structure controls); `item form saves a draft and shows "Draft, not yet approved"`, `field errors map from the 422 errors map`, `not provided is never shown as none`, `Jain-friendly and Vegan need Veg`; `price editor enforces 1–6 entries and labels with two or more`, `price on request hides the entries`, `price editor reloads the row on 409`; Kannada keys complete (the existing i18n test).
- [ ] **Step 2–3:** implement → `pnpm check` PASS.
- [ ] **Step 4: first browser run** (`.claude/rules/frontend.md`): open the menu screen and item form (rendered in an app route or a test harness page) at 360 px, tablet and desktop, English and Kannada, with axe (WCAG 2.1 A and AA); fix what it finds, with a unit test where it can.
- [ ] **Step 5:** commit `feat(web): menu editor package with item form and price editor`; push.

### Task 8: Quick screen and menu settings

**Model:** Sonnet 5.5, `high` (concurrent edits and controls by capability).

**Files:** Create `packages/menu-editor/src/{QuickScreen.tsx,MenuSettings.tsx,quick.test.tsx,settings.test.tsx}`. Modify `index.ts`, `en.ts`, `kn.ts` (`quick.*`, `settings.*`).

**Interfaces:** Produces `<QuickScreen rid api />`, `<MenuSettings rid api />`.
- [ ] **Step 1: failing tests.** `quick screen toggles availability and saves at once`, `shows the display rule only while unavailable`, `edits prices inline with the price editor`, `a 409 reloads the row and says so`, `Staff see no visibility control`; `settings change tax display and the unavailable default per capability`.
- [ ] **Step 2–3:** implement → `pnpm check` PASS.
- [ ] **Step 3a: first browser run:** the quick screen and settings at 360 px, tablet and desktop, English and Kannada, with axe; fix what it finds.
- [ ] **Step 4:** commit `feat(web): quick availability and price screen, menu settings (FR-4.11)`; push.

### Task 9: Dashboard routes

**Model:** Sonnet 5.5, `medium` (route wiring like T6).

**Files:** Modify `apps/restaurant-dashboard/src/{routes.tsx,RestaurantHome.tsx,routes.test.tsx}`, `apps/admin-dashboard/src/{routes.tsx,restaurants/Detail.tsx,restaurants.test.tsx}`, both apps' `package.json` (`@menuly/menu-editor`), `pnpm-lock.yaml`.

**Interfaces:** Consumes Task 7–8 components; routes per the design notes, each guarded by its capability.
- [ ] **Step 1: failing tests.** `restaurant routes open the menu, item, quick and settings screens`, `Staff home leads to the quick screen`, `admin restaurant page links to the menu`, `Support reaches the quick screen but not the menu editor controls`, `Staff cannot open the menu screen` (forbidden page).
- [ ] **Step 2–3:** wire → `pnpm check` PASS.
- [ ] **Step 4:** commit `feat(web): menu routes in both dashboards`; push.

### Task 10: Journeys

**Model:** Sonnet 5.5, `medium` (journeys like T6's).

**Files:** Create `e2e/journeys/{menu-entry,quick-update}.spec.ts`. Modify `e2e/global-setup.ts` (after the seed, copy the five catalog tables into `e2e_snap_<table>` with `CREATE TABLE … AS SELECT`) and `e2e/lib/db.ts` (`resetState`: `UPDATE menu_items SET approved_revision_id = NULL`, then delete revisions, price entries, items, categories, menus, then insert back from the `e2e_snap_*` tables in the reverse order).

Journeys (axe on every screen, WCAG 2.1 A and AA, desktop and 360 px):
- `menu-entry`: a Menuly Admin opens E2E Bistro's menu, adds `Starters`, adds `Paneer Tikka` with Half and Full prices, veg, Jain-friendly, `contains` `milk`; a second item with price on request; reorders the categories; the Owner opens the restaurant dashboard, sees both items as drafts, edits the description and saves, sets tax display to inclusive, hides the category.
- `quick-update`: Staff of E2E Cafe at 360 px opens the quick screen from Home, marks `Masala Dosa` unavailable with "hide", changes `Filter Coffee` to ₹35, sees no menu editor controls and no visibility switch.
- [ ] **Step 1:** write → `make e2e` FAIL where wiring is missing.
- [ ] **Step 2:** wire until `make e2e` passes (Chromium here; Firefox and WebKit in CI, reported as such).
- [ ] **Step 3:** commit `test(e2e): menu entry and quick update journeys`; push.

### Build-phase end checks

- [ ] `make check` (with `MENULY_TEST_DATABASE_URL`).
- [ ] `make migrate` and `make rlscheck` on a fresh local database.
- [ ] `make e2e` (Chromium; Firefox and WebKit on the pull request).
- [ ] Docs 02, 03, 04, 05, 07, 09 updated in the tasks that change the behaviour; doc 00 §0 and doc 06 at the close.

## Exit check (doc 06 T7) and evidence

| Item | Evidence |
|---|---|
| One menu per restaurant | `TestCreateAndRenameCategory` (one menu row under concurrent first writes) |
| Categories | Task 3 tests; journey `menu-entry` |
| Items | `TestCreateItem`, `TestMoveToForeignCategoryRefused`, `TestArchivedItemLeavesMenuRead` |
| Price entries 1–6, amount > ₹0, label rule, standard and custom labels | `TestPriceEntriesRuleTrigger`, `TestValidatePrices`, `TestPriceEntryIDsAreStable`; `price editor …` tests |
| Price on request | `TestSwitchToPriceOnRequestRemovesEntries`; journey `menu-entry` |
| Tax display | `TestTaxDisplayAndUnavailableDefault`; journey `menu-entry` |
| Availability, unavailable display rule | `TestStaffUpdatesPricesAndAvailability`, `TestUnavailableDisplayRule`; journey `quick-update` |
| Visibility (items, and categories per D-106) | `TestItemVisibilityNotForStaff`, `TestCategoryVisibilityIsFastUpdate` |
| Dietary class with Jain-friendly and Vegan | `TestValidateContent`; `Jain-friendly and Vegan need Veg` |
| Allergen three states with the FSSAI list | `TestValidateContentAllergens`, `TestVocabSeed`, `not provided is never shown as none` |
| Quick availability and price screen for Staff | Task 8 tests; journey `quick-update` |
| Isolation and permission suites green | `TestPermissionSuite`, `TestIsolationSuite`, `TestCatalogIsolation`, `TestStaffCannotEditGovernedContent` |

## Progress

| Task | State | Commit |
|---|---|---|
| Plan | written 2026-12-19; design note 1 decided by the founder; spec review done (2 High, 6 Medium, 12 Low: all applied; the CLAUDE.md finding was already fixed in `f44db17`); approved by the founder (2026-12-19) | `5e91a34`, `f44db17`, `46f9e3e`, `aab0f88` |
| 1 Catalog migration | done 2026-12-19. `TestCatalogIsolation`, `TestNoInternalReadOnCatalog`, `TestPriceEntriesRuleTrigger` (19 cases), `TestRevisionContentImmutableAfterDraft`, `TestOneOpenDraftPerItem`, `TestAllergenCodesOnlyWithContains`, `TestVocabSeed`, `TestTenantMenuSettingsGrants`, `TestCatalogGrants`, `TestCatalogMigrationDownAndUp` RED (relation missing) then GREEN; `TestIsolationSuite` green with the catalog tables in its snapshot; `make migrate`, `make rlscheck` OK on a fresh database; `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set | `55067d2` |
| 2 Catalog and content rules | done 2026-12-19. `TestValidatePrices` (27 cases), `TestValidateCategoryName`, `TestValidateContent` (28), `TestValidateContentAllergens` (12), `TestHashCanonical` (golden JSON and SHA-256), `TestChangedFields`, `TestVocabularies`, `TestVocabListsMatch`, `plaintext` `TestValid` RED (undefined) then GREEN under `-race`; `FuzzValidatePrices` and `FuzzValidateContent` 15 s each clean; `make check` exit 0 | `c941c4e` |
| 3 Categories and the menu read | done 2026-12-19. `TestCreateAndRenameCategory`, `TestConcurrentFirstCategoriesMakeOneMenu` (5 parallel first writes: one menu, 5 positions), `TestCategoryVisibilityIsFastUpdate`, `TestReorderNeedsExactSet`, `TestArchiveCategoryNeedsNoItems`, `TestStaleCategoryRenameConflicts`, `TestMenuReadForEveryRole`, `TestStructureNeedsItsCapability`, `TestReadOnlyRestaurantRefusesCatalogWrites` RED (route not in the contract) then GREEN under `-race`; `TestPermissionSuite`, `TestIsolationSuite` and `TestEveryRouteHasARule` walk the new routes and pass; `make go-lint`, `make sqlc-check`, `pnpm openapi:lint` clean; `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set | `839a6c3` |
| 4 Items and drafts | done 2026-12-19. `TestCreateItem`, `TestCreateItemNeedsBothCapabilities`, `TestSaveDraftInPlaceAndNew`, `TestStaleDraftSaveConflicts`, `TestDraftRecordsEveryEditor`, `TestConcurrentFirstDraftSaves` (5 parallel: one 200, four 409), `TestSaveAndApproveNotOffered`, `TestMoveToForeignCategoryRefused` (Owner and Menuly Admin), `TestReorderItemsNeedsExactSet`, `TestArchivedItemLeavesMenuRead`, `TestStaffCannotEditGovernedContent`, `TestMenuReadQueryCount` (300 items: 5 queries, counted with a pgx tracer), content `TestCreateAndSaveDraft`, `TestSaveDraftOfAStaleVersionIsRefused`, and `TestVocabListsMatch` with the OpenAPI dietary and allergen enums. The tests were written before the code but first run after it; a mutation check (the draft ID and version test removed) made `TestStaleDraftSaveConflicts` fail, so that test bites. `make go-lint`, `pnpm openapi:lint`, `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set | `7d76d58` |
| 5 Fast-update fields | done 2026-12-19. `TestStaffUpdatesPricesAndAvailability` (Staff, Owner, Manager, Support and Menuly Admin 200, Photographer 404), `TestPriceEntryIDsAreStable`, `TestForeignPriceEntryIDRefused` (another item's, another restaurant's and an unknown ID, as Owner and as Menuly Admin), `TestSwitchToPriceOnRequestRemovesEntries`, `TestStalePriceUpdateConflicts`, `TestPricesEventBeforeAfter`, `TestUnavailableDisplayRule`, `TestItemVisibilityNotForStaff`, `TestTaxDisplayAndUnavailableDefault`, `TestFastUpdateLeavesDraftUntouched` RED (route not in the contract) then GREEN under `-race`; `TestVocabListsMatch` now compares the OpenAPI price-label enums with the vocabulary; `make go-lint`, `pnpm openapi:lint`, `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set | `df6c663` |
| 6 Seed data | done 2026-12-19. `TestSeedIdempotent` extended (2 categories, 3 items, 3 entries, one draft per item for E2E Cafe once after two runs; E2E Bistro stays empty). Written before the code but first run after it with the database up (an earlier run was skipped, no `MENULY_TEST_DATABASE_URL`), so no observed RED run. `make check` exit 0 with `MENULY_TEST_DATABASE_URL` set | `7cf1c99` |
| 7 `@menuly/menu-editor` | done 2026-12-19. `parseRupees` table, menu screen (order, add, rename, buttons for reorder, hide, archive with the `category_not_empty` message, capabilities), item form (saves a draft and shows "Draft, not yet approved", 422 field errors, a 409 reloads and says so, not provided never shown as none, Jain-friendly and Vegan need Veg, create with prices), price editor (1–6, labels with two or more, price on request, 409 calls `onConflict`, 422 on rows) and a label-in-name test for both languages: 43 tests, RED first (modules missing), then GREEN; a mutation (old Kannada word) made the label-in-name test fail. First browser run in a throwaway harness (not committed) at 360, 768 and 1280 px, English and Kannada, menu, item and new-item pages, axe WCAG 2.1 A and AA: first run found the global input styles breaking the checkboxes and selects (CSS fixed) and, in Kannada, `label-content-name-mismatch` on Up and Down (strings fixed, unit test added); final run 18 pages, 0 violations, no horizontal overflow, no console errors. `pnpm check` exit 0. `make check` failed once on the existing auth-ui test R27 (passes 3 of 3 alone; first `pnpm check` and the rerun of `make check` passed), so a load-related flake, not fixed here | (this commit) |

### Rulings

- **Task 1: offers table.** Design notes say offers are created by T8 and Task 1's interface list names no offers table, so `menu_item_revision_offers` and the immutability of its rows come with T8's migration; `offer_valid_from` and `offer_valid_to` are in the revision now. Cost if wrong: T8 adds one table and one trigger.
- **Task 1: `approved_photo_version_id`.** The column is left out until T9 (doc 05 §3.3 lists it; the plan names only its foreign key). Cost if wrong: T9 adds one nullable column.
- **Task 1: extra checks.** `label_custom` must be trimmed and 1–30 characters, `content_sha256` 32 bytes, `based_on_revision_id` a composite foreign key into the same restaurant's revisions, so a stored value is never malformed or a cross-link. Cost if wrong: none for T7 callers, which already validate the same rules.
- **Task 1: immutability trigger.** The trigger rejects a content change when the row was not a draft before **or** is not one after the UPDATE (the plan words it as `OLD.state <> 'draft'`, and also requires that one UPDATE cannot change content while leaving `draft`). Both rules hold. `version`, `state` and `submitted_at` stay changeable.
- **Task 1: D-106.** The migration and doc 05 call category visibility a fast-update field under D-44; D-106 is written to the register in Task 3 and referenced from then on, so no document points to a missing entry.
- **Task 1: sqlc models.** `make sqlc-check` failed once the migration landed because every package's generated `models.go` lists all tables; they are regenerated and committed here (no query changed).
- **Task 1: local test database.** The cloud container has PostgreSQL 16 installed but stopped; it was started with `pg_ctlcluster 16 main start` and a throwaway superuser for `MENULY_TEST_DATABASE_URL` (not committed).
- **Task 2: the amount guard.** The plan says "1,00,00,000 paise (₹10,00,000)", two figures that differ by ten. The rupee figure is named four times (design note, Review Focus 5, the `parseRupees` table, the exit table), so `MaxAmountPaise` is ₹10,00,000 = 100,000,000 paise. Cost if wrong: a typing guard one decimal place off; one constant.
- **Task 2: label duplicates.** "Unique per item, also against the English text of a standard label" is read as: a custom label cannot repeat another label on the same item, whether that is a custom label or the English text of a standard label the item uses (`half` and custom `Half` conflict; custom `Half` alone does not). Two entries with the same standard code also conflict. Cost if wrong: a custom label equal to a standard text on an item without it is allowed.
- **Task 2: price entry counts.** An entry list that breaks the count rule (none or seven for `listed`, any for `on_request`) reports only `prices: entries_count`, not the entries' own errors. Cost if wrong: one more round trip for a user who has both kinds of error.
- **Task 2: `plaintext` package.** The text rule (valid UTF-8, no control characters, length in characters) is used by categories, labels and every content field, so it is one function in `internal/platform/plaintext`; `tenancy` keeps its own copy of the same rule for now. Cost if wrong: none.
- **Task 2: OpenAPI enums in `TestVocabListsMatch`.** No catalog schema exists in `openapi.yaml` before Task 3, so the test compares the Go lists with the seeded terms and the Go label texts with the seeded English labels; the OpenAPI enums are added to it in Tasks 3 to 5 where the schemas that use them are introduced (price labels in Task 5, dietary class and allergen codes in Task 4). Cost if wrong: the three-way check is complete two tasks later.
- **Task 2: empty allergen state.** `Validate` reads an empty `allergen_state` as `not_provided` (the default of D-16). Cost if wrong: none; the API always sends the state.
- **Task 3: four queries, not five.** The menu read runs four queries (settings, categories, items, price entries). The fifth, the open drafts, arrives with `content.OpenDrafts` in Task 4, which adds the `draft` field to the item schema; the Task 4 query-count test (300 items: 5 queries) stays as written. Cost if wrong: none.
- **Task 3: `tenancy.MenuSettings` now.** The plan produces it in Task 5, and Task 3's menu read consumes it. It is added now as a read only (`tenancy/menusettings.go`, one query); Task 5 adds the two setters beside it. Cost if wrong: none.
- **Task 3: no-ops and reorders.** A rename to the same name, a visibility set to its current value and a reorder to the current order change nothing: no new version, no event. A reorder does not bump a category's `version`, because that version guards the name and the visibility; a rename after another editor's reorder is not a conflict. `category.reordered {moved_count}` counts the categories whose position changed. Cost if wrong: an editor who reorders and renames at once sees no false 409.
- **Task 3: class B events registered now.** `edit.conflict_detected` and `edit.validation_failed` (doc 09 §4.5) are registered in Task 3, the first task that uses them, with `target_type` ∈ `category`, `item`, `revision`, `restaurant` so Tasks 4 and 5 add no schema change. The service logs them (`Service.Logger`); `field_errors` carries field names and codes only. Cost if wrong: none.
- **Task 3: D-106.** Written to the register as Confirmed (the founder's plan-phase decision of 2026-12-19) beside D-105; D-44 is not changed. Doc 02 §4.2, doc 04 §2, §6.1, §6.2, §7 invariant 5, doc 03 routes table and doc 09 §4.5 name category visibility; the `MatrixRow` texts in `authz/capabilities.go` equal the doc 04 rows.
- **Task 3: category lock for Task 4.** `ArchiveCategory` locks the category row (`FOR UPDATE`) and then counts its unarchived items. Task 4's create item and move item must lock the target category the same way (`CategoryForUpdate`), or an item can enter a category while it is archived. Cost if wrong: an unarchived item in an archived category.
- **Task 3: generated client.** `packages/api-client/src/schema.d.ts` is regenerated (`pnpm api-client:generate`); the OpenAPI price-label enum stays a plain string until Task 5, as the plan says.
- **Task 7: no item archive, move or reorder control.** The plan's Task 7 lists category structure only, and Task 8 is the quick screen, so FR-4.13 for items and moving or reordering items are reachable by the API but have no screen yet. Cost if wrong: one more small task (buttons on the item form and menu screen). Founder to say whether it belongs in T7.
- **Task 7: `@menuly/menu-editor` depends on `@menuly/dashboard-shell`** for `outcome` and the testkit; the apps wire it in Task 9. `ItemForm` takes `backTo` and `categoryId` (the route reads `?category=`), `MenuScreen` takes `itemPath`, so the routes stay in the apps.
- **Task 7: Kannada placeholder rule (D-104).** Eleven Kannada strings had a Kannada word after a placeholder; they now put the placeholder last ("ಹೆಸರು ಬದಲಿಸಿ: {name}"). The visible short words of the buttons must be inside their accessible names (WCAG 2.5.3), so the Kannada "Up" and "Down" words start the longer label.
- **Task 4: function signatures.** `content.CreateDraft` takes the time (`now`), so the service's clock sets `created_at`; `content.SaveDraft` takes the draft loaded by the new `content.OpenDraft` (`cur Draft`) instead of `draftID` and `version`: the service compares the request's draft ID and version with the open draft first, and `SaveDraft`'s UPDATE guards the version again (`content.ErrStale`). Both record their events under the context's audit actor. Cost if wrong: none for callers outside catalog; T8 builds on the same functions.
- **Task 4: references in a body are field errors.** A `category_id` in a request body that is not an unarchived category of the restaurant is 422 `category_id: category_unknown` (create item, move item); an item or category in the path that is not the restaurant's is 404. Cost if wrong: a client reads one status for another.
- **Task 4: no-ops and reorders.** A move to the item's own category, a draft save that changes no field and an item reorder to the current order change nothing: no new version, no event. An item reorder does not bump `version` (it guards the fast-update fields). One `item.structure_updated {changes: ["order"]}` per item whose position changed.
- **Task 4: provenance.** On creation every field that holds a value takes the actor's kind (`team_entered` for an internal actor, `restaurant_provided` otherwise); the name and the allergen state always hold a value. On a save, a changed field takes the saver's kind, an unchanged one keeps its own, and a field that became empty leaves the map. Cost if wrong: provenance of a cleared field is lost; the event `revision.saved` still names it.
- **Task 4: the race on a first draft.** The item row lock (`FOR UPDATE`) serializes two first saves, and the second gets 409 `version_conflict`. A unique violation on `one_open_draft_per_item` or the revision number is also mapped to 409. Mutation check: with the lock removed the concurrency test still passes, because the mapped violation answers 409 as well; both layers hold, and the test does not tell them apart.
- **Task 4: the draft in the menu read.** The menu read carries each item's open draft for every role with `dashboard.view`, Staff included, because the quick screen shows item names from the draft until T8 approves content, and the draft has allergen data. Cost if wrong: Staff can read draft content; the founder can restrict the field to `content.draft.edit` holders.
- **Task 4: events.** `item.created`, `item.structure_updated`, `item.archived`, `revision.created`, `revision.saved` and `revision.allergen_state_set` are registered with closed schemas (doc 09 §4.5 already lists them). `revision.created` writes `fields_present` and `provenance` in the form's field order; `save_seq` is the draft's version after the save, so at least 2.
- **Task 4: price entry IDs on create.** The create request has no `id` on its price entries (the schema is closed); the service refuses one anyway (`prices[i].id: entry_unknown`).
- **Task 5: Support and the display rule.** Doc 04 §6.1 gives Support the price and availability row, not the fast-update row, so Support (admin) gets 403 on the item display rule and the restaurant's unavailable default, and on visibility and tax display; Menuly Admin and Platform Owner hold all of them. The plan's test list names Support only for prices and availability. Cost if wrong: none.
- **Task 5: return type.** `UpdatePrices` returns a `MenuItem` without a draft (the plan says `Item`); the route answers `{version, price_mode, prices}`, which the dashboards use to refresh one row. It never loads or locks the draft. Cost if wrong: none.
- **Task 5: no-ops.** A price request that changes nothing (same mode, same entries with the same IDs, labels, amounts and order), an availability, rule, visibility or setting that is already the value, change nothing: no version, no event. A request still checks the version first, so a stale one is 409 even when it would change nothing.
- **Task 5: the restaurant version.** Both menu settings are guarded by `restaurants.version`, which every change to either setting, to the kind, the assignee or the slug bumps; a form for the settings reloads `settings.version` from the menu read after another change. Cost if wrong: a false 409 when an admin changes the restaurant's kind while the Owner edits the tax display.
- **Task 5: the restaurant-wide unavailable default stays with the item rule** (the plan's [R]): Staff may set it. The founder may restrict it to `catalog.tax_display.update` holders; that is one capability in `catalogRoutes`, one in `adminCatalogRoutes` and the tests that name Staff.
- **Task 5: a rule change is `item.availability_updated`** with `from` equal to `to`, as doc 09 §4.5 says; `restaurant.unavailable_default_changed` is new there. `item.prices_updated` carries `price_mode_before` and `price_mode_after`.

## Handoff

- **Goal:** T7 catalog and fast-update fields (doc 06 row T7).
- **Status:** build rounds A and B done: the whole T7 back end. Task 1 `55067d2`; Task 2 `c941c4e`; Task 3 `839a6c3`; Task 4 `7d76d58`; Task 5 `df6c663`; the plan table's hash commits are `78505d4`, `99f0bf8`, `b5d50ad`, `9f74f6e`, `ec6ec97`. No task is in progress. Next is round C: Task 6 (seed data) and Task 7 (`@menuly/menu-editor`); then round D (Tasks 8–10) and the build-phase end checks.
- **Files changed (round B):** `services/api/internal/catalog/{catalog,items,fastupdate,handlers}.go`, `queries.sql`, `store/`, and the tests `{env,handlers,items,fastupdate}_test.go`; `services/api/internal/content/{drafts.go,queries.sql,store/,drafts_integration_test.go,vocab_test.go}`; `services/api/internal/tenancy/{menusettings.go,queries.sql,store/}`; `services/api/internal/audit/{events.go,registry_test.go}` (16 events); `services/api/internal/authz/capabilities.go` (two matrix row texts); `services/api/internal/httpserver/server.go` (`catalogRoutes`, `adminCatalogRoutes`); `services/api/openapi/openapi.yaml` and the generated `packages/api-client/src/schema.d.ts`; `services/api/sqlc.yaml`; docs 02, 03, 04, 07 (D-106), 09; this plan file.
- **Decisions made:** the rulings of Tasks 3 to 5 are in the plan's "Rulings" list, each with its cost if wrong. For the founder's eye: D-106 is in the register as Confirmed, from the plan-phase decision; every role with `dashboard.view`, Staff included, reads each item's open draft in the menu read; Staff may set the restaurant's unavailable default; both menu settings share `restaurants.version`; Support gets 403 on the display rule, visibility, tax display and the default.
- **Questions for the founder:** (1) still open from round A: confirm or change the ₹10,00,000 amount guard (100,000,000 paise) and the reading of the custom-label duplicate rule. (2) Should Staff see draft content in the menu read, or only holders of `content.draft.edit`? (3) Restrict the restaurant-wide unavailable default to the Owner and Managers (`catalog.tax_display.update`)? Each is a small change in `catalogRoutes` and `adminCatalogRoutes`, plus the tests that name Staff.
- **Commands and tests run:** per task, the new tests were run under `-race` with `MENULY_TEST_DATABASE_URL` set to the local PostgreSQL 16, and `make check` ended with exit 0 after Tasks 3, 4 and 5 (gitleaks, Go lint, Go tests including the permission, isolation and route-completeness suites, `sqlc-check`, `pnpm check`). `make go-lint`, `make sqlc-check` and `pnpm openapi:lint` were clean. Tasks 3 and 5: the new tests failed first because the route was not in the OpenAPI contract, then passed. Task 4: the tests were written before the code but first run after it, so no behavioural RED run; a mutation check (the draft ID and version check removed) made `TestStaleDraftSaveConflicts` fail, and a second mutation (the item row lock removed) did not fail `TestConcurrentFirstDraftSaves`, because a mapped unique violation also answers 409. Not run: `make e2e`, `make security-check`, `make infra-check`, any review, `TestMenuReadQueryCount` on a production-sized database (it counts statements with a pgx tracer on 300 items).
- **Review results:** none yet (no review phase). No open finding.
- **Open issues and known limits:** CI on this branch's pushes is not seen: no check runs exist for any commit of the branch. Doc 05 and doc 06 are not updated for the step (done at the step's close). The OpenAPI file holds both route groups twice (about 2,000 added lines); a future change touches both. `tenancy` still keeps its own copy of the plain-text rule. The catalog HTTP tests copy about 250 lines of `memberEnv` helpers from the tenancy tests.
- **Traps found:** the price-entry rule is a deferred trigger, so a test (or a seed) inserts an item and its entries in one transaction (`seedItemWith`). A restaurant has one Owner (`one_owner_per_restaurant`): create it once per test. After any `openapi.yaml` change `make check` fails at `api-client:check` until `pnpm api-client:generate` runs. A new `queries.sql` needs its own block in `sqlc.yaml`, and every store package gets a full `models.go`. The audit registry rejects a schema without `properties` (use `"properties": {}`) and `registry_test.go` pins the full event list. `audit.LogEvent` panics under `go test` for an unregistered class B event. `FOR UPDATE` on the item, the category and the menu row is what serializes first writes; Task 4's create and move lock the target category the same way `ArchiveCategory` does. Support holds only the price and availability row of doc 04 §6.1. The shell does not keep `MENULY_TEST_DATABASE_URL` between commands: export it in the same command (the container's PostgreSQL 16 runs, the role `menuly_test` has a throwaway local password).
- **Lessons:** (1) A plan's Interfaces blocks named a forward use (Task 3 consumed `tenancy.MenuSettings`, produced in Task 5); the pre-flight scan should list consumers that come before their producer, and the plan should say which task adds the read half. Proposed as a line in doc 13 §8 for the founder to approve. (2) A shared test helper package for the HTTP environment (`memberEnv`) would replace the copy in `internal/catalog`; proposed as a small refactor before the next module, not a rule. (3) Carried from round A: state a figure in one unit only in the plan's Global Constraints.
- **Next action:** `/clear`, `/model sonnet`, `/effort medium` (Task 6 is `medium`, Task 7 is `high`), `/start T7`: build round C, Tasks 6 and 7.
