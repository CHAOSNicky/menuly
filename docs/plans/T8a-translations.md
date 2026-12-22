# T8a Translations (Kannada, Hindi, Tamil): implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (CLAUDE.md: T8a is not a subagent-driven step). The build session runs on Sonnet 5.6 at the effort each task's **Model** line names; the founder sets `/effort` before a task whose level differs (doc 13 §6.6). Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** the menu can be read in Kannada, Hindi and Tamil. The Menuly team translates the approved English of items, category names and custom price labels, and checks each translation. The Owner or a Manager approves the languages the restaurant selected, through one review request per language; Menuly approves the others. An English change marks its translations outdated until they are approved again. The fixed public words (dietary classes, allergens, standard price labels) get approved labels in the three languages. Nothing is public until T11; approval never publishes (D-13).

**Architecture:** a new `translation` module owns the language selection, the translations (one table, one state machine for the three subject types) and the vocabulary labels. `content` keeps review requests: a request with a `locale` holds translations of that language only, and `content` calls `translation` to decide them and to mark translations outdated in the transaction that approves new English. `translation` never imports `content`. The Languages screen and the translation view of the review screen live in `@menuly/approvals`; the translation sheet and the vocabulary page live in the admin dashboard.

**Tech stack:** as T8; no new dependency.

**Spec:** doc 06 row T8a; doc 02 §4.3, E8 (FR-8.1 to FR-8.7), E6; doc 03 §5, §12 ("Languages"); doc 04 §5.3, §5.9, §6.1, §6.2, §7 invariants 7, 11, 12, 16, 18; doc 05 §2, §3.3 (vocabularies), §3.4, §3.5, §3.8; doc 09 §4.6, §4.9; D-10, D-11, D-13, D-17, D-18, D-25, D-28, D-35, D-44, D-51, D-53, D-64, D-101, D-103, D-104, D-108, D-110; design notes 1 to 4 below (founder, 2026-12-21).

## Global Constraints

- The repository is public: test values are placeholders (`owner@example.test`, `Masala Dosa`).
- **Locales:** `kn`, `hi`, `ta` (D-53). English (`en`) is the source and never a translation locale (D-17).
- **Approval never publishes (D-13).** No automatic transliteration (D-18). `origin` is always `human` in T8a (D-25).
- **English first (design note 1):** the source of an item is its **approved** revision; an item without one cannot be translated. A category name and a custom price label need no approval (D-44, D-63), so their current text is the source.
- **Subjects:** `item` (name, description, ingredients, portion), `category_name` (name), `price_label_custom` (name; one translation per distinct label text of the restaurant, exact match, not per price entry). The restaurant description is translated from T10, which creates it.
- **Source hash:** `source_sha256` = SHA-256 of the canonical JSON `{"description":…|null,"ingredients":[…],"name":"…","portion":…|null}` of the English text only. A price, offer, dietary, allergen or order change does not change it.
- **Content hash:** `content_sha256` = SHA-256 of the canonical JSON of `description`, `ingredients`, `locale`, `name`, `portion`, `source_sha256` (hex) and `subject_type`. Every check, approval and decision names the hash the person saw (D-11); another current hash is 409 `content_changed`, nothing written.
- **States:** `draft`, `checked`, `awaiting_approval`, `changes_requested`, `approved`, `outdated`, `superseded`, `discarded`. Allowed transitions, and nothing else:
  - `draft → checked` (Menuly's check, D-64); `checked → draft` (edited, or its English changed);
  - `draft | checked → approved` (Menuly approves a language Menuly approves; the approval is also the check);
  - `checked → awaiting_approval` (sent in a review request);
  - `awaiting_approval → approved | changes_requested`; `awaiting_approval → checked` (request cancelled); `awaiting_approval → draft` (its English changed);
  - `draft | checked | changes_requested → discarded` (discarded by the team, or replaced by the next save);
  - `approved → outdated` (its English changed); `approved | outdated → superseded` (a newer translation is approved).
- **Text that was sent never changes:** `submitted_at` is set at the first send and never cleared. A save on a row with `submitted_at` discards that row and creates a new one whose `editors` start with the earlier ones, so a review request always shows exactly what was asked (D-11).
- **At most one open row** (`draft`, `checked`, `awaiting_approval`, `changes_requested`) and **at most one live row** (`approved`, `outdated`) per restaurant, subject and locale.
- **Who approves (D-51):** `restaurant_language_approvers` names `restaurant` or `menuly_team` per locale; no row means `menuly_team` (design note 2).
  - Menuly's languages: an internal user holding `translation.approve_menuly`; capacity `menuly_language_approver`, channel `in_app_review`, no evidence. The approver may be the translator (design note 2).
  - The restaurant's languages: normally decided through a review request. An Owner or Manager holding `translation.approve` (capacity `restaurant_approver`, channel `in_app_review`), or an internal user holding `restaurants.translation.approve` on their behalf (`menuly_on_behalf`, `internal_on_behalf`) with D-108 evidence and never one of the translation's `editors` (409 `own_edit`). Two more ways, as for items: a Platform Owner's own translation (note 8; D-13, D-101 (h), D-109) and a recorded external approval (note 9; D-12, D-110).
- **Text rules:** trimmed, `plaintext.Valid` (which keeps ZWJ and ZWNJ), at most these characters **[R]** (one and a half times the English limits, since Indic text counts combining signs): item name 150, description 750, portion 120, ingredient 90, category name 120, price label 45. A letter or mark of a script other than the language's own, Latin, Common or Inherited is 422 `wrong_script`.
- **Complete** (needed to check or approve, not to save): a name; a description and a portion exactly when the English has them; as many ingredients as the English. Codes: `name_required`, `description_required`, `portion_required`, `ingredients_count`. A field the English does not have is refused at save: `not_in_source`.
- **Capabilities** (all seeded in T5, none added): `translation.languages.select`, `translation.approve` (restaurant); `restaurants.languages.select`, `translation.review`, `translation.approve_menuly`, `restaurants.translation.approve`, `restaurants.own_edit.approve`, `content.external_approval.record`, `review.request.send`, `platform.settings.manage` (internal). Checks are by capability, never by role name (invariant 12).
- **Lock order:** the restaurant row, then review requests in ascending ID, then categories, then items, then translations, each in ascending ID. `ReorderItems` already locks the category before its items; `MoveItem` changes to the same order (Task 4). Every path that may touch a pending translation target locks its request first; a request sent while waiting for the subject lock is 409 `in_open_review`, as in T8.
- Restaurant routes answer 404 without access, 403 without the capability, 403 `restaurant_read_only` on unsafe methods while read-only; admin routes use `InternalRestaurant`, the vocabulary uses `Internal`.
- Field errors are 422 problem `validation`; no translated text, label text or note in an event or a log.
- Every endpoint is in `openapi.yaml`, declared through `authz.Routes`, and its handler tests use `openapitest.Check`. Every event is registered with a closed schema and listed in doc 09.
- Every dashboard string exists in English and Kannada; Claude writes the Kannada (D-28, D-104). Translated text and its inputs carry `lang`. Every view has loading, empty and error states.
- Emails are English only and never carry menu content (D-103).
- Migrations are expand-only (D-75); the T8 release stays a working switch-back target. T8 does not know translations, so two things repair themselves: a trigger returns the waiting translations of a cancelled request to `checked` (Task 1), and an `approved` row whose `source_sha256` is not current counts as outdated everywhere (`Save`, `Confirm`, the sheet, the counts, `Publishable`).
- Never touch `.github/workflows/release.yml` or `deploy.yml`; no `tofu`, no AWS command, no deploy.

## Review Focus

1. **English changes while a translation waits:** the Owner has the Kannada request open, and the item's English is changed and approved. The old translation is never approved against the new English; its target is set aside, the request still closes, and the screen says why. Tests: Task 5 `TestEnglishChangeSetsPendingTargetAside`, Task 6 `TestDecisionAfterEnglishChangeConflicts`.
2. **The translator saves against English that has moved on:** a save names the `source_sha256` it was written for; a different current source is 409 `source_changed` and the typed text stays on the screen. Tests: Task 4 `TestSaveAgainstOldSourceConflicts`, Task 10 `typed text survives a source change`.
3. **Text pasted into the wrong language:** Hindi or Telugu in the Kannada sheet is refused with `wrong_script`; Kannada with ZWNJ or ZWJ, and Latin brand names, are accepted and stored unchanged. Tests: Task 2 `TestWrongScript`, `TestJoinersKept`.
4. **The language selection changes in the middle:** Menuly approves Hindi while the Owner takes Hindi over: the two run one after the other, and an approval after the change is 409 `language_not_menuly`. A request already sent stays decidable; earlier approvals stand. Tests: Task 4 `TestMenulyApproveRacesLanguageChange`, Task 6 `TestSelectionChangeKeepsSentRequest`.
5. **English goes back to an earlier wording:** A → B → A leaves the translation outdated until someone confirms or approves it again (D-17). Test: Task 5 `TestRevertedEnglishStaysOutdated`.

---

## Design notes

Decisions of the founder in the plan phase (2026-12-21), recorded in the register in Task 1:

1. **English first, and what makes a translation outdated (D-111; qualifies D-17):** the team translates approved English only. A translation becomes outdated only when its own English text changes, not for a price, offer, dietary or allergen change. "Still correct" approves it again, by whoever approves that language, without retyping.
2. **Who checks and who approves (D-112; qualifies D-13, D-51, D-64, D-101 (h)):** the translator may do Menuly's check, and may approve in a language Menuly approves. Until the Owner, a Manager or the team on their behalf selects a language, Menuly approves it. A changed selection applies to later approvals; earlier approvals stand.
3. **Restaurant approval (D-113; qualifies D-51):** one review request per language, with "Approve all" or a comment on single entries. The restaurant comments and does not edit the text.
4. **Fixed public words (D-114; decides FR-8.6 for the vocabularies):** Claude drafts the Kannada, Hindi and Tamil labels of the platform vocabularies; a Platform Owner approves them on an admin page before they can be public.

**Approaches considered.** For storage: the two tables of doc 05 §3.4 (items and texts) or one table with a subject type. One table is chosen: the states, checks, approvals and queries are the same, and `publication_translations` already addresses translations by subject type. For restaurant approval: a separate translation approval flow or T8's review requests. Review requests are chosen: emails, queue, assignee, evidence and "Approve all" exist; the cost is that the decision code handles two kinds of target.

Calls made in the plan, approved with it by the founder (2026-12-21); Task 1 records note 12 in D-114:

5. **Outdated is stored, not computed:** the English change moves `approved` rows to `outdated` in the same transaction, so a return to the earlier wording does not silently approve the translation again (D-17). Readers for publishing also compare the source hash (`translation.Publishable`), so a marking missed by the T8 release after a switch-back can never publish an old translation.
6. **English change and open rows:** `draft` and `changes_requested` rows keep their text and show "English changed"; `checked` returns to `draft`; `awaiting_approval` returns to `draft` (its text stays as sent; the next save makes a new row) and its target is set aside with the decision `source_changed`, counted in `archived_count` (the count of targets set aside, whether the subject was archived or its English changed).
7. **Send creates and sends in one step:** a translation request has no draft state. The sheet's "Send for approval" takes every `checked` translation of the language (at most 300 per request; the rest go in the next one). Its title is prefilled with the language's name.
8. **A Platform Owner's own translation** in a language the restaurant selected needs no separate approval (D-13, D-101 (h), D-109): "Approve my translation" approves a complete `draft` or `checked` row whose only editor is the Platform Owner (`platform_owner_own_edit`, `in_app_save_and_approve`, no evidence: translated text is not dietary data).
9. **An approval given outside the app** (WhatsApp, phone) for a translation that waits in a request is recorded as for items (D-12, D-110): the Owner or Manager who agreed is the approver, the employee is the recorder and never one of the `editors`, with evidence. It approves; it does not request changes.
10. **Changes-requested email:** one email per decision batch and editor, not one per entry.
11. **Not in T8a:** the restaurant description (T10), freezing approved translations in a baseline and `enabled_locales` (T11), the public menu's own interface words such as "Price on request" and the allergen-state sentences (T12). Task 12 writes these into the doc 06 rows as "Required from T8a".
12. **"Jain-friendly" and "Vegan"** join the platform vocabulary as two more fixed public words, since they are columns of an item and no vocabulary term holds them; they follow D-114.

**Routes** (relative to `/api/restaurants/{rid}` and `/api/admin/restaurants/{rid}`; "—": not in that group):

| Method and path | Restaurant capability | Internal capability |
|---|---|---|
| `GET /languages` (per locale: `approver`, counts `total`, `approved`, `outdated`, `waiting`, `missing`) | `translation.languages.select` | `restaurants.access_all` |
| `PUT /languages/{locale}/approver` (`approver`, `from`; 409 `version_conflict` when `from` is not the current value) | `translation.languages.select` | `restaurants.languages.select` |
| `GET /translations/{locale}` (the sheet) | — | `translation.review` |
| `PUT /translations/{locale}` (save one draft) | — | `translation.review` |
| `POST /translations/{locale}/check` | — | `translation.review` |
| `POST /translations/{locale}/approve` | — | `translation.approve_menuly` |
| `POST /translations/{locale}/discard` | — | `translation.review` |
| `POST /translations/{locale}/approve-own` (note 8) | — | `restaurants.own_edit.approve` |
| `POST /translations/{locale}/confirm` ("Still correct") | — | `translation.review`; handler also `translation.approve_menuly` when Menuly approves the language |
| `POST /translations/{locale}/review-requests` (`title`, `assigned_to`, `translation_ids`) | — | `review.request.send` |
| `GET /review-requests/{id}`, `POST /review-requests/{id}/decisions` (existing) | `content.approve`; handler also `translation.approve` for a request with a locale | existing; handler also `restaurants.translation.approve` for a request with a locale |
| `POST /review-requests/{id}/external-approvals` (note 9; requests with a locale only) | — | `content.external_approval.record` |
| `GET /api/admin/vocabulary`, `POST /api/admin/vocabulary/{locale}/approve` | — | `platform.settings.manage` (`Internal`) |

For the admin decisions route, the route rule stays `restaurants.content.approve` and the handler checks `restaurants.translation.approve` as well; both are held by the same roles. The batch routes read their body with `httpx.DecodeJSONLimit` and a 64 KiB limit (300 entries do not fit the default 16 KiB).

**Screens and what they must know:**

| Screen | Needs |
|---|---|
| Languages (both dashboards) | `GET /languages`; capability to select |
| Translation sheet (admin) | `GET /translations/{locale}`: approver, per subject the source text and hash, the live row, the open row (state, version, hash, comment, `only_editor_is_me`), `waiting_for_english` count; the review assignees |
| Review request (both) | the request's `locale` and `translations[]`: `target_id`, `decision`, `comment`, `subject_type`, source, live text or `null`, proposed text, `content_sha256` |
| Vocabulary (admin) | every term with its English label and per locale `label`, `approved` |

Landing pages changed: the restaurant home and the admin restaurant page gain a "Languages" link, and the admin navigation gains "Vocabulary" (Platform Owner only). Journeys rerun: `restaurant-invitation`, `restaurant-onboarding`, `password-reset`, `restaurant-optional-totp`, `ui-language`, `menu-entry`, `internal-first-login`, `approval`.

## File structure

```text
services/api/migrations/00014_translations.sql          # translations, language approvers, request locale, source_changed, vocab drafts and policies
services/api/internal/translation/
  text.go, text_test.go                                  # locales, Text, Validate, Complete, hashes, states (pure)
  languages.go                                           # selection and progress counts
  translations.go                                        # save, discard, check, Menuly and own approval, confirm, sheet
  decisions.go                                           # Send, Approve, RequestChanges, Reopen, MarkOutdated (called by content)
  publishable.go                                         # approved and current translations, for T11
  vocabulary.go                                          # list and approve
  handlers.go, queries.sql, store/
services/api/internal/content/translation_requests.go    # request with a locale: send, decide, external approval, read, set aside
services/api/internal/content/{workflow,reviews,reviews_handlers}.go, queries.sql
services/api/internal/catalog/{catalog,items}.go         # rename, move, archive, save and approve: locks and outdated marking
services/api/internal/notify/                            # translation_changes email; language in the review email
services/api/internal/platform/db/db.go                  # InVocabularyTx
services/api/internal/httpserver/server.go, audit/events.go, openapi/openapi.yaml, sqlc.yaml
packages/approvals/src/{LanguagesScreen,TranslationDiff}.tsx, ReviewScreen.tsx, approvalsApi.ts
apps/admin-dashboard/src/translations/{Sheet,SheetRow,SendDialog,TranslationRoutes}.tsx, translationsApi.ts
apps/admin-dashboard/src/vocabulary/Vocabulary.tsx
apps/restaurant-dashboard/src/LanguagesRoute.tsx
e2e/journeys/translations.spec.ts
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1–3, **B** Tasks 4–6, **C** Tasks 7–8, **D** Tasks 9–11, **E** Task 12 and the build-phase end checks.

### Task 1: Migration and decisions

**Model:** Sonnet 5.6, `high` (RLS, triggers, grants).

**Files:** Create `services/api/migrations/00014_translations.sql`, `services/api/internal/translation/migration_integration_test.go`. Modify `services/api/internal/authz/access_test.go` (`snapshot()` adds the two tables), `internal/catalog/migration_integration_test.go` (`TestVocabSeed` also expects the two new terms: 21 in all), doc 04 §1 (one Translation aggregate), doc 07 (D-111 to D-114 from design notes 1 to 4), doc 05 §2, §3.3 (vocabulary terms and policies; `app_tenant` may update labels), §3.4 (as built, one table), §3.5 (`locale`, `source_changed`), §3.8 (`publication_translations.subject_id` becomes `subject_key text`).

**Interfaces:** Produces (SQL):
- `restaurant_language_approvers` as doc 05 §3.4.
- `translations`: `id uuid PK`, `restaurant_id`, `locale CHECK IN ('kn','hi','ta')`, `subject_type CHECK IN ('item','category_name','price_label_custom')`, `item_id uuid`, `category_id uuid`, `label_text text`, `subject_key text GENERATED ALWAYS AS (coalesce(item_id::text, category_id::text, label_text)) STORED`, `source_revision_id uuid` (items only), `source_sha256 bytea`, `name text`, `description text`, `ingredients text[] NOT NULL DEFAULT '{}'`, `portion text`, `origin CHECK IN ('ai_draft','human')`, `content_sha256 bytea`, `state`, `editors uuid[]`, `review_comment text` (≤ 1000), `checked_by uuid`, `checked_at`, `submitted_at`, `created_by`, `created_at`, `updated_at`, `version int DEFAULT 1`. `UNIQUE (restaurant_id, id)`. Composite foreign keys to `menu_items`, `menu_categories`, `menu_item_revisions`. Checks: exactly the subject column of the type is set; the length limits of the Global Constraints (the limit per ingredient through an immutable SQL function, since a CHECK cannot loop over `text[]`); both hashes 32 bytes; `checked_by` and `checked_at` both null or both set; name not null outside `draft`, `discarded`.
- Partial unique indexes `one_open_translation` and `one_live_translation` on `(restaurant_id, subject_type, subject_key, locale)`; index `(restaurant_id, locale, state)`.
- Trigger `translation_immutable` (`check_violation`): subject, locale, `created_by`, `created_at` never change; text, `source_*`, `content_sha256`, `editors` and `origin` change only when `submitted_at` is null, the old state is `draft` or `checked` and the new state is `draft`; `submitted_at` is never cleared; the state changes only along the Global Constraints list.
- `review_requests.locale text NULL CHECK (locale IN ('kn','hi','ta'))`; `review_targets.decision` check adds `source_changed`.
- Trigger `translations_reopen_on_cancel` on `review_requests`: when a request with a locale becomes `cancelled`, the translations of its pending targets that are still `awaiting_approval` become `checked`. `CancelReview` does this itself with events (Task 6), so the trigger acts only for the T8 release.
- RLS enabled and forced with `tenant_isolation`, `migrator_all`, `readonly_read` on the two new tables; no `internal_read`. Grants: `app_tenant`, `app_platform` `SELECT, INSERT, UPDATE` on both; `app_readonly` `SELECT`.
- `vocab_labels`: RLS enabled and forced; `SELECT` for every role that has it today; `UPDATE` for `app_tenant` only where `current_setting('app.vocabulary_write', true) = 'on'` and `locale <> 'en'` (a setting of its own, set only by `db.InVocabularyTx` in Task 8, so no restaurant or internal transaction can write); `migrator_all`; `GRANT UPDATE (label, reviewed_by, reviewed_at)` to `app_tenant`. Label check: 1 to 60 characters.
- `vocab_terms.kind` check adds `dietary_attribute`, with the terms `jain_friendly` (1) and `vegan` (2) and the English labels "Jain-friendly" and "Vegan". Items keep their two boolean columns.
- Seed 63 draft labels (`reviewed_by`, `reviewed_at` null), exact copy:

| Kind, code | kn | hi | ta |
|---|---|---|---|
| dietary `veg` | ಸಸ್ಯಾಹಾರ | शाकाहारी | சைவம் |
| dietary `non_veg` | ಮಾಂಸಾಹಾರ | मांसाहारी | அசைவம் |
| dietary `egg` | ಮೊಟ್ಟೆ | अंडा | முட்டை |
| dietary_attribute `jain_friendly` | ಜೈನರಿಗೆ ಸೂಕ್ತ | जैन-अनुकूल | ஜைனர்களுக்கு ஏற்றது |
| dietary_attribute `vegan` | ವೀಗನ್ | वीगन | வீகன் |
| allergen `gluten_cereals` | ಗ್ಲುಟನ್ (ಧಾನ್ಯಗಳು) | ग्लूटेन (अनाज) | குளூட்டன் (தானியங்கள்) |
| allergen `crustaceans` | ಕಠಿಣಚರ್ಮಿಗಳು (ಸೀಗಡಿ, ಏಡಿ) | क्रस्टेशियन (झींगा, केकड़ा) | ஓட்டுமீன்கள் (இறால், நண்டு) |
| allergen `milk` | ಹಾಲು | दूध | பால் |
| allergen `eggs` | ಮೊಟ್ಟೆ | अंडे | முட்டை |
| allergen `fish` | ಮೀನು | मछली | மீன் |
| allergen `peanuts` | ಕಡಲೆಕಾಯಿ | मूंगफली | வேர்க்கடலை |
| allergen `tree_nuts` | ಮರದ ಬೀಜಗಳು (ಬಾದಾಮಿ, ಗೋಡಂಬಿ) | मेवे (बादाम, काजू) | மரக்கொட்டைகள் (பாதாம், முந்திரி) |
| allergen `soybeans` | ಸೋಯಾಬೀನ್ | सोयाबीन | சோயாபீன்ஸ் |
| allergen `sulphites` | ಸಲ್ಫೈಟ್‌ಗಳು | सल्फाइट | சல்பைட்டுகள் |
| price_label `half` | ಅರ್ಧ | आधा | அரை |
| price_label `full` | ಪೂರ್ಣ | पूरा | முழு |
| price_label `regular` | ಸಾಮಾನ್ಯ | सामान्य | சாதாரண |
| price_label `large` | ದೊಡ್ಡದು | बड़ा | பெரியது |
| price_label `plate` | ಪ್ಲೇಟ್ | प्लेट | பிளேட் |
| price_label `single` | ಸಿಂಗಲ್ | सिंगल | சிங்கிள் |
| price_label `double` | ಡಬಲ್ | डबल | டபுள் |

- [ ] **Step 1: failing tests:** `TestTranslationSubjectCheck` (table: each type with the wrong, no or two subject columns fails); `TestOneOpenOneLive`; `TestTranslationImmutable` (text change in `awaiting_approval`, `approved`, `outdated` fails; in `checked` passes only with the move to `draft`; any text change once `submitted_at` is set fails); `TestTranslationTransitions` (every pair of the eight states against the list); `TestTranslationIsolation` (B reads and writes none of A's rows in both tables, with a positive control); `TestVocabUpdatePolicy` (a restaurant transaction and an `all_restaurants` internal transaction: 0 rows updated; with `app.vocabulary_write`: updated; an `en` row never); `TestVocabDraftsSeeded` (21 terms × 3 locales, none reviewed); `TestSourceChangedDecisionAllowed`; `TestCancelBySQLReopensTranslations`; `TestIngredientLengthLimit`.
- [ ] **Step 2:** run `go test ./internal/translation/...` → FAIL (relation does not exist).
- [ ] **Step 3:** write the migration, with a Down that first removes what T8 cannot hold (approvals of translation targets, and requests with a locale with their targets, with the refusing triggers switched off for those statements as migration 00013 does), then the new terms and labels, and restores the earlier checks. The migration test runs Up, Down and Up with such rows present.
- [ ] **Step 4:** `make migrate`, `make rlscheck`, the tests, and the T7 and T8 migration tests → PASS.
- [ ] **Step 5:** `make check`; commit `feat(db): translations, language approvers and vocabulary drafts (D-17, D-51, D-111 to D-114)`; push.

### Task 2: Translation rules (pure Go)

**Model:** Sonnet 5.6, `high` (the canonical hashes).

**Files:** Create `services/api/internal/translation/text.go`, `text_test.go`.

**Interfaces:** Produces:
- `Locales = []string{"kn","hi","ta"}`; `SubjectItem = "item"`, `SubjectCategory = "category_name"`, `SubjectLabel = "price_label_custom"`; state constants `StateDraft` … `StateDiscarded`; `CanTransition(from, to string) bool`.
- `type Text struct { Name, Description, Portion string; Ingredients []string }`.
- `SourceHash(src Text) [32]byte`; `ContentHash(locale, subjectType string, source [32]byte, t Text) [32]byte`.
- `Validate(locale, subjectType string, src, t Text) (Text, error)`: normalizes (trim) and checks length, plain text, script, `not_in_source`; fields `name`, `description`, `portion`, `ingredients`, `ingredients[i]`; codes `text_too_long`, `text_invalid`, `wrong_script`, `not_in_source`, `ingredients_count` (more than the English has).
- `Complete(src, t Text) error`: the codes of the Global Constraints.

- [ ] **Step 1: failing tests:** `TestSourceHashGolden` and `TestContentHashGolden` (hex computed once from the canonical JSON written out in the test); `TestValidate` (table: each limit at and one over, control character, line break, extra portion); `TestWrongScript` (each locale with text of the other two, Telugu and Malayalam; mixed Latin and own script passes; the Devanagari danda `।` in Tamil passes, because it is not a letter); `TestJoinersKept` (`ಸಲ್ಫೈಟ್‌ಗಳು` with ZWNJ round-trips byte for byte); `TestComplete` (table); `TestCanTransition` (every pair); `FuzzValidate` (never panics; output validates again unchanged).
- [ ] **Step 2:** run → FAIL (undefined).
- [ ] **Step 3:** implement. Script check: every rune where `unicode.IsLetter` or `unicode.IsMark` is in the locale's table (`unicode.Kannada`, `unicode.Devanagari`, `unicode.Tamil`), `unicode.Latin`, `unicode.Common` or `unicode.Inherited`.
- [ ] **Step 4:** `go test -race ./internal/translation/...` → PASS; fuzz 15 s clean.
- [ ] **Step 5:** commit `feat(translation): text rules, hashes and states (D-17, D-18)`; push.

### Task 3: Language selection

**Model:** Sonnet 5.6, `high` (permissions in both route groups).

**Files:** Create `services/api/internal/translation/languages.go`, `handlers.go`, `queries.sql`, `languages_test.go`. Modify `services/api/sqlc.yaml`, `httpserver/server.go` (`translationRoutes`, `adminTranslationRoutes`), `audit/events.go`, `openapi.yaml`, `packages/api-client/src/schema.d.ts` (`pnpm api-client:generate`), doc 03 §5 (named exception: `translation` reads approved revisions, category names and custom price labels as its English source, and inserts the `approvals` row of a translation in the transaction that approves it) and §12.

**Interfaces:**
- Produces: `ApproverRestaurant = "restaurant"`, `ApproverMenuly = "menuly_team"`; `ApproverOf(ctx, tx, rid uuid.UUID, locale string) (string, error)` (no row: `menuly_team`); `LockApprover(ctx, tx, rid, locale) (string, error)` (restaurant row `FOR SHARE`, then `ApproverOf`); `SetApprover(ctx, tx, rid, by uuid.UUID, locale, from, to string, now time.Time) error` (restaurant row `FOR UPDATE`; `from` differs from the current value: `ErrVersionConflict`; no change: no event); `Languages(ctx, tx, rid) ([]Language, error)` with `Language{Locale, Approver string; Total, Approved, Outdated, Waiting, Missing int}`. `Total` counts unarchived items with approved English, unarchived categories and distinct custom labels of unarchived items; every count covers the same subjects as `Total`; `Outdated` includes an `approved` row whose source is not current; `Waiting` counts `awaiting_approval`; `Missing` counts subjects with neither an open nor a live row.
- `translation.Handlers{Pool; Now; Logger}`; an unknown locale in the path is 404.
- Event `restaurant.language_approver_changed {locale, from, to}` (class A).

- [ ] **Step 1: failing tests:** `TestDefaultIsMenuly`; `TestSetApproverAudited` (one event with from and to; setting the same value writes none); `TestSetApproverStaleConflicts`; `TestLanguageCounts` (one subject in each condition, and an archived item with an approved translation that counts nowhere); `TestLanguageRoutesPermissionMatrix` (Owner, Manager 200; Staff 403; Platform Owner, Menuly Admin 200; Support reads and cannot set; Photographer 404, as every user without restaurant access); `TestLanguagesForeignRestaurantIsNotFound`; `TestReadOnlyRestaurantRefusesSelection`.
- [ ] **Step 2–4:** FAIL → implement → PASS; `make check`.
- [ ] **Step 5:** commit `feat(translation): the restaurant selects the languages it approves (D-51, D-112)`; push.

### Task 4: Draft, check, Menuly approval and the sheet

**Model:** Sonnet 5.6, `high` (approval rules, concurrency).

**Files:** Create `services/api/internal/translation/translations.go`, `translations_test.go`, `handlers_test.go`. Modify `handlers.go`, `queries.sql`, `store/`, `server.go`, `audit/events.go` (`translation.created`, `translation.state_changed`; `approval.recorded` enums gain `item_translation`, `text_translation`, `menuly_language_approver`; the `target_type` enums of `edit.version_conflict` and `edit.validation_failed` gain `translation`), `catalog/items.go` (`MoveItem` locks the target category, then the item; the errors and their order stay), `openapi.yaml`, `schema.d.ts`, doc 03 §12, doc 04 §5.9 (states as built), §7 invariant 7 (Menuly's languages: the approver may be the translator), doc 09 §4.6, §4.9.

**Interfaces:**
- Consumes: Tasks 2 and 3.
- Produces:
  - `type Subject struct { Type string; ID uuid.UUID; Label string }`; `Source(ctx, tx, rid, s Subject, lock bool) (Text, [32]byte, *uuid.UUID, error)`: the current English, its hash and, for an item, the approved revision's ID; 404 `not_found` for an archived or foreign subject; 409 `english_not_approved` for an item without an approved revision. With `lock`, the item or category row is locked `FOR UPDATE`. A custom label is its own source, so its hash never changes. Whether an unarchived item still uses it (`LabelInUse`; 404 when not) is checked by `Save`, `Check`, `Confirm` and `Send` only: a decision on a label that went out of use since the send stays possible, so "Approve all" never fails on it.
  - `Save(ctx, tx, rid uuid.UUID, by uuid.UUID, in SaveInput, now) (Translation, error)`, `SaveInput{Locale string; Subject Subject; SourceSHA256 [32]byte; OpenID *uuid.UUID; Version int32; Text Text}`: updates the open `draft` or `checked` row to `draft` (`editors` plus the saver, the check cleared); on `changes_requested`, or a row with `submitted_at`, discards it and creates a new row whose `editors` start with the earlier ones; creates a row when there is none; `awaiting_approval` is 409 `translation_locked`; a wrong ID or version is `ErrVersionConflict`; an old source is 409 `source_changed`. A 23505 on `one_open_translation` is `ErrVersionConflict` (two first saves of a label have no row to lock).
  - `Discard(ctx, tx, rid, by, locale string, list []Seen, now) error`: `draft`, `checked` or `changes_requested → discarded`; the live row stays.
  - `ApproveOwn(ctx, tx, rid, by, locale string, list []Seen, now) error` (note 8): restaurant languages only (409 `language_not_restaurant`), `draft` or `checked`, complete, `editors` exactly the caller (409 `not_own_edit`).
  - `type Seen struct { ID uuid.UUID; SHA256 [32]byte }`; `Check(ctx, tx, rid, by, locale string, list []Seen, now) error`; `ApproveMenuly(ctx, tx, rid, by, locale string, list []Seen, now) error`; `Confirm(ctx, tx, rid, by, locale string, list []Seen, now) error`. Each takes 1 to 300 entries, all or none; field errors name `translations[i]`. All refuse a translation whose `source_sha256` is not the current one (409 `source_changed`), except `Discard`, and `Confirm`, which takes `outdated` rows (and `approved` rows whose source is not current, moved to `outdated` first), copies the text to the current source (`Validate` and `Complete` again, 422 when the English gained or lost a field) and leaves the copy `approved` in Menuly's languages or `checked` in the restaurant's; the copy's `editors` are the earlier ones plus the confirmer; an existing open row is 409 `translation_open` (discard it first). `ApproveMenuly`, `ApproveOwn` and `Confirm` call `LockApprover` first, in the same transaction; `ApproveMenuly` on a restaurant language is 409 `language_not_menuly`. `Confirm` takes `canApprove bool` (the caller's `translation.approve_menuly`) and refuses with 403 when Menuly approves and it is false, so the check uses the locked value.
  - `approveRow(ctx, tx, rid, in approval) (uuid.UUID, error)`: supersedes the live row, approves, inserts the `approvals` row (`item_translation` for an item, otherwise `text_translation`) and records `approval.recorded` and `translation.state_changed`; reused by Task 6.
  - `Sheet(ctx, tx, rid, locale) (Sheet, error)`: approver, `waiting_for_english`, and rows in menu order (categories with their items, then labels), each with source text and hash, `live` and `open`; at most five queries whatever the menu size.

- [ ] **Step 1: failing tests:**
  - `TestSaveCreatesThenUpdates`; `TestSaveAgainstOldSourceConflicts`; `TestSaveStaleVersionConflicts`; `TestSaveOnAwaitingIsLocked`; `TestTwoFirstSavesConflict` (two goroutines, for an item and for a label: one row, the other 409); `TestItemWithoutApprovedEnglishRefused`; `TestDraftEnglishIsNotTheSource` (an open English draft leaves the source unchanged); `TestSourceHashTextOnly` (two approved revisions that differ only in offers, dietary and allergen data: the same hash); `TestSaveOnSentTextMakesNewRow`; `TestDiscardThenConfirm`; `TestDiscardAwaitingIsLocked`.
  - `TestCheckNeedsCompleteText`; `TestEditAfterCheckReturnsToDraft`; `TestCheckStaleHashConflicts`.
  - `TestMenulyApprovesOwnTranslation`; `TestMenulyApproveSupersedesLive`; `TestMenulyApproveRestaurantLanguageRefused`; `TestMenulyApproveRacesLanguageChange` (sentinel pattern of REVIEW.md item 8); `TestApproveOwnTranslation` (Platform Owner, sole editor: `platform_owner_own_edit`); `TestApproveOwnRefusedWithAnotherEditor`; `TestApproveOwnRefusedInMenulyLanguage`; `TestBatchIsAtomic`; `TestBatchLimit` (300 pass through the handler, 301 refused); `TestBatchAndReorderDoNotDeadlock` (a check batch with items and categories against `ReorderItems` and `MoveItem`; 50 rounds).
  - `TestConfirmMenulyLanguageApproves`; `TestConfirmRestaurantLanguageIsChecked`; `TestConfirmWhenEnglishGainedDescription` (422 `description_required`); `TestConfirmKeepsEditors`; `TestConfirmRacesLanguageChange`; `TestConfirmStaleApproved` (made stale by direct SQL).
  - `TestLabelTranslatedOncePerRestaurant` (two items with "Family pack": one sheet row; `family pack` is a second one).
  - `TestSheetQueryCount` (300 items: at most five queries); `TestSheetOrderAndCounts`.
  - `TestTranslationRoutesPermissionMatrix` (every route × seven roles); `TestForeignTranslationIsNotFound` (B's IDs through A's path, positive control).
- [ ] **Step 2–4:** FAIL → implement → PASS with `MENULY_TEST_DATABASE_URL` (check with `-v` that the database tests ran); `make check`.
- [ ] **Step 5:** commit `feat(translation): drafts, Menuly's check and approval, the sheet (D-51, D-64)`; push.

### Task 5: Outdated translations and the source for publishing

**Model:** Sonnet 5.6, `high` (locks across T7 and T8 code).

**Files:** Create `services/api/internal/translation/decisions.go`, `publishable.go`, `outdated_test.go`, `services/api/internal/content/translation_requests.go`. Modify `content/workflow.go` (`Approve`, `lockPath`, `Withdraw`), `content/reviews.go` (`DecideReview`, `LockRequestsOfItem`, `SetAsideTargetsOfItem`), `content/queries.sql`, `catalog/items.go` (`SaveAndApprove`), `catalog/catalog.go` (`RenameCategory`, `ArchiveCategory`), `audit/events.go`, doc 04 §5.3, §5.9, doc 09 §4.9.

**Interfaces:**
- Produces:
  - `translation.MarkOutdated(ctx, tx, rid uuid.UUID, s Subject, source [32]byte, sourceRevision *uuid.UUID, now) (awaiting []uuid.UUID, err error)`: for rows whose `source_sha256` differs: `approved → outdated`, `checked → draft`, `awaiting_approval → draft`; returns the last group; records `translation.marked_outdated {locale, subject_type, source_revision_id}` per `approved` row and `translation.state_changed` for the others. Unchanged text changes nothing.
  - `content.LockTranslationRequests(ctx, tx, rid uuid.UUID, items, categories []uuid.UUID) ([]uuid.UUID, error)`: the sent requests with a pending translation target on those subjects, locked in ascending ID.
  - `content.SetAsideTranslations(ctx, tx, rid uuid.UUID, ids, locked []uuid.UUID, decision string, now) error` (`source_changed` or `item_archived`): updates counts and closes finished requests as `SetAsideTargetsOfItem` does; a request not in `locked` is 409 `in_open_review`.
  - `translation.Publishable(ctx, tx, rid) ([]Published, error)`: rows `approved` whose `source_sha256` equals the current source, with `ID, Locale, Subject, Text`. T11 freezes exactly these; a missing entry shows English (D-18).
- Signatures of T8 stay. `Approve` calls `LockTranslationRequests` itself after the item lock: a no-op for the requests its caller already locked. `LockForDecision` checks after the item lock, as T8 does for the revision's requests, that no other translation request holds the item (409 `in_open_review`).
- Lock changes: `LockForDecision` and `SaveAndApprove` lock the revision's requests and the item's translation requests in one ascending query before the item; `DecideReview` on item revisions locks its own request together with the translation requests of the decided items, ascending, before any item. `Withdraw` still refuses only for requests that hold the revision itself.

- [ ] **Step 1: failing tests** (sent translation requests are inserted by a test helper, `seedSentRequest`; sending is Task 6): `TestEnglishChangeMarksOutdated` (through `SaveAndApprove`, `Approve` and `DecideReview`; all three locales; other items untouched); `TestNonTextChangeKeepsApproved` (offer, allergen and dietary changes); `TestDraftSaveDoesNotOutdate`; `TestRevertedEnglishStaysOutdated`; `TestEnglishChangeSetsPendingTargetAside` (decision `source_changed`, counts right, a request with nothing pending closes); `TestCategoryRenameMarksOutdated`; `TestRenameToSameNameKeepsApproved`; `TestArchiveItemSetsTranslationTargetsAside`; `TestArchiveCategorySetsTranslationTargetsAside`; `TestWithdrawAllowedWhileTranslationWaits`; `TestPublishable` (excludes every state but `approved`, archived subjects and labels out of use; excludes an `approved` row whose source hash was made stale by direct SQL).
- [ ] **Step 2–4:** FAIL → implement → PASS, including every T8 test of `content` and `catalog` unchanged; `make check`.
- [ ] **Step 5:** commit `feat(translation): an English change marks translations outdated (D-17, D-111)`; push.

### Task 6: Translation review requests

**Model:** Sonnet 5.6, `high` (approval by the restaurant and on its behalf).

**Files:** Modify `content/translation_requests.go`, `content/reviews.go` (`CancelReview`, `DecideReview`, `GetReview`), `reviews_handlers.go`, `queries.sql`, `translation/decisions.go`, `server.go`, `audit/events.go` (`review.changes_requested.target_type` gains `item_translation`, `text_translation`), `openapi.yaml`, `schema.d.ts`, doc 02 FR-6.4, FR-6.5, FR-8.3, doc 03 §12, doc 04 §5.3, doc 09 §4.6. Create `content/translation_requests_test.go`.

**Interfaces:**
- Consumes: `translation.approveRow` (exported here as `translation.Approve(ctx, tx, rid, in ApproveInput, now) (uuid.UUID, error)` with `ApproveInput{ID uuid.UUID; SHA256 [32]byte; Approver uuid.UUID; Capacity, Channel string; RecordedBy *uuid.UUID; ApprovedAt time.Time; Evidence *Evidence; ReviewTarget, ReviewRequest *uuid.UUID; SentAt *time.Time}` (the last two fill `review_request_id` and `seconds_since_sent` of `approval.recorded`) and `translation.Evidence{Method string; AgreedBy uuid.UUID; AgreedAt time.Time; Note string}`, already validated by `content.checkEvidence` with the request's `sent_at` as the lower bound).
- Produces:
  - `translation.Send(ctx, tx, rid, locale string, list []uuid.UUID, now) (map[uuid.UUID]Sent, error)` (`checked → awaiting_approval`; `Sent{SHA256 [32]byte; SubjectType string}`), `translation.Reopen(ctx, tx, rid, list []uuid.UUID) error` (`awaiting_approval → checked`), `translation.RequestChanges(ctx, tx, rid, id uuid.UUID, sha [32]byte, by uuid.UUID, comment string, now) error`, `translation.Editors(ctx, tx, rid, ids []uuid.UUID) (map[uuid.UUID][]uuid.UUID, error)`.
  - `content.SendTranslations(ctx, tx, rid, by uuid.UUID, locale, title string, assignee *uuid.UUID, list []uuid.UUID, now) (ReviewRequest, []uuid.UUID, error)`: calls `LockApprover`, creates and sends; returns the Owner and active Managers. A language Menuly approves is 409 `language_not_restaurant`; a translation that is not `checked` is 422 `translation_not_checked` on `translation_ids[i]`.
  - `content.RecordExternalTranslations(ctx, tx, rid, id, approver, recorder uuid.UUID, ev Evidence, list []Decision, now) error` (note 9): body `{approver_user_id, evidence, translations: [{target_id, content_sha256}]}`; the rules and field errors of T8's external approval (`approver_invalid`, `evidence_required`, 409 `own_edit`); a request without a locale is 404. All or none, through the same lock path as `DecideReview`.
  - `ReviewRequest.Locale *string`; `ReviewDetail.Translations []TranslationTarget`; the JSON gains `locale` and `translations`; `targets` is empty for a request with a locale. `POST …/decisions` keeps its body.
  - `ChangesNotice` gains `Translation bool`; for a request with a locale, `DecideReview` returns one notice per editor other than the decider.

- [ ] **Step 1: failing tests:** `TestSendTranslations` (request `sent_to_owner`, rows `awaiting_approval`, hashes frozen, recipients); `TestSendMenulyLanguageRefused`; `TestSendUncheckedRefused`; `TestSendRacesEnglishChange` (one wins; never an awaiting row with an old source); `TestApproveAllTranslations` (request `completed`, rows `approved`, one approval each with `restaurant_approver`); `TestRequestChangesOnOneTranslation` (comment stored, the rest approved, `partially_completed`; the next save starts with the earlier editors); `TestOnBehalfTranslationNeedsEvidence`; `TestOnBehalfTranslationRefusedForEditor`; `TestExternalTranslationApproval` (the Owner is the approver, the employee the recorder, the approval time is the agreement); `TestExternalTranslationRefusedForEditor`; `TestExternalOnItemRequestIsNotFound`; `TestDecisionAfterEnglishChangeConflicts`; `TestDecideLabelOutOfUse`; `TestSendRacesLanguageChange`; `TestEnglishApprovalAndTranslationDecisionDoNotDeadlock` and `TestTwoRequestsCrossingItemsDoNotDeadlock` (goroutines, 50 rounds, sentinel pattern); `TestDecideTranslationsNeedsCapability` (a role with `content.approve` only: 403); `TestCancelReturnsTranslationsToChecked`; `TestSelectionChangeKeepsSentRequest`; `TestItemRequestUnchanged` (`locale` null, `translations` empty); `TestTranslationRequestIsolation`; `TestPatchTranslationRequest` (assignee changes; title and targets 409 `review_state`).
- [ ] **Step 2–4:** FAIL → implement → PASS; regenerate the client; `make check`.
- [ ] **Step 5:** commit `feat(content): one review request per language (D-51, D-113)`; push.

### Task 7: Emails

**Model:** Sonnet 5.6, `medium` (follows T8's review emails).

**Files:** Create `services/api/internal/notify/templates/translation_changes_requested.txt`. Modify `notify/review_job.go`, `review_job_test.go`, `templates.go`, `queries.sql`, `templates/review_requested.txt`, the worker registration in `services/api/cmd/menuly`, `content.Notifier` and its implementation `notify.ReviewQueue` (`review_job.go`), `audit/events.go` (`email.sent.template`), doc 03 jobs table, doc 09 §4.4.

**Interfaces:** Produces `TranslationChangesEmailArgs{RestaurantID, ReviewRequestID, UserID uuid.UUID; DecidedAt time.Time}` (`restaurant_id` is required: the RLS policy refuses the job without it) (kind `notify.translation_changes_email`, unique by args; `DecidedAt` is the decision's time, so one email per batch and editor); `Notifier.TranslationChanges(ctx, tx, rid, request uuid.UUID, decidedAt time.Time, users []uuid.UUID) error`. The link is `{admin origin}/restaurants/{rid}/translations/{locale}`. The review email says "12 Kannada translations" instead of "12 changes" for a request with a locale. The worker follows T8's rule: it sends only to an active internal user who holds `translation.review` and `restaurants.access_all` and sees the restaurant under the access mode (D-08), and only while one of the user's translations of that batch is still `changes_requested`.

- [ ] **Step 1: failing tests:** `TestReviewEmailNamesLanguage` (one and many); `TestReviewEmailForItemsUnchanged`; `TestTranslationChangesEmailOncePerBatch` (three comments in one decision: one email per editor; a later batch: another); `TestTranslationChangesEmailSkipsFormerReviewer`; `TestTranslationChangesEmailSkipsUnassigned`; `TestTranslationChangesEmailSkipsCorrected`; `TestTranslationChangesEnqueuedByTenantRole`; `TestTranslationTemplateHasNoContent`.
- [ ] **Step 2–4:** FAIL → implement → PASS; `make check`.
- [ ] **Step 5:** commit `feat(notify): translation review emails (D-35, D-103)`; push.

### Task 8: Platform vocabulary

**Model:** Sonnet 5.6, `high` (a platform-wide write).

**Files:** Create `services/api/internal/translation/vocabulary.go`, `vocabulary_test.go`, `apps/admin-dashboard/src/vocabulary/Vocabulary.tsx`, `vocabulary.test.tsx`. Modify `platform/db/db.go` and its tests (`InVocabularyTx`), `handlers.go`, `server.go` (`vocabularyRoutes`), `audit/events.go`, `openapi.yaml`, `schema.d.ts`, `apps/admin-dashboard/src/routes.tsx` (`/vocabulary`, nav key `vocabulary.title`, `platform.settings.manage`), i18n, doc 03 §12, doc 09 §4.9.

**Interfaces:** Produces `Vocabulary(ctx, tx) ([]Term, error)` (`Term{Kind, Code, English string; Labels map[string]Label}`, `Label{Text string; Approved bool}`); `ApproveVocabulary(ctx, tx, by uuid.UUID, locale string, labels []VocabLabel, now) error` with `VocabLabel{Kind, Code, Seen, Label string}`: sets the label and marks it reviewed, all or none; `Seen` differing from the stored label is 409 `content_changed`; the same script and plain-text rules as Task 2, at most 60 characters. `db.InVocabularyTx(ctx, pool, user uuid.UUID, fn)` sets `app.user_id` and `app.vocabulary_write = on` for the transaction and nothing else, so it sees no restaurant. Event `vocabulary.label_approved {kind, code, locale, text_changed}` (platform event). T11 and T12 read only labels with `reviewed_at` set and fall back to English.

Behaviour: one language at a time (tabs), terms grouped by kind, English beside an input, a "Not approved" badge; "Approve" per row and "Approve all (n)" for the rows not approved; an edited approved label needs Approve again and stays as stored until then.

- [ ] **Step 1: failing tests:** Go: `TestApproveVocabulary`, `TestApproveVocabularyStaleConflicts`, `TestApproveVocabularyWrongScript`, `TestVocabularyTxSeesNoRestaurant`, `TestVocabularyPermission` (Platform Owner only; Menuly Admin, Support, Photographer 403; no route in the restaurant group). Web: `lists drafts as not approved`; `approve all sends every unapproved row with the label seen`; `an edited label is sent with its new text`; `a conflict reloads and keeps the typed text`; `navigation hidden without the capability`.
- [ ] **Step 2–4:** FAIL → implement → PASS; open the page at 360 px and desktop in both UI languages with axe; `make check`.
- [ ] **Step 5:** commit `feat(admin): approve the fixed public words in Kannada, Hindi and Tamil (D-114)`; push.

### Task 9: Languages screen

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `packages/approvals/src/LanguagesScreen.tsx`, `languages.test.tsx`, `apps/restaurant-dashboard/src/LanguagesRoute.tsx`, `apps/admin-dashboard/src/translations/TranslationRoutes.tsx`. Modify `packages/approvals/src/{approvalsApi,index}.ts`, both `routes.tsx` (`/r/:rid/languages`, nav key `languages.title`, `translation.languages.select`; `/restaurants/:rid/languages`, `restaurants.access_all`), `RestaurantHome.tsx`, `restaurants/Detail.tsx`, `routes.test.tsx`, i18n.

**Interfaces:** Produces `<LanguagesScreen api rid canSelect sheetPath? />`; `sheetPath(locale)` adds the "Open translations" link (admin, `translation.review`).

Behaviour: one row per language, named in the UI language and in its own script (ಕನ್ನಡ, हिन्दी, தமிழ்), with the choice "Your restaurant approves" or "Menuly approves", saved on change with a visible result, and the counts in words. A short text says that a change applies to later approvals.

- [ ] **Step 1: failing tests:** `shows Menuly as the default`; `saves with the value it replaced`; `a conflict reloads the choice`; `a failed save restores the choice and says so`; `read-only without the capability`; route tests: Staff has no link and gets the 403 screen.
- [ ] **Step 2–4:** FAIL → implement → PASS; browser check at 360 px and desktop, both UI languages, axe; `pnpm check`.
- [ ] **Step 5:** commit `feat(web): choose who approves each language (D-51)`; push.

### Task 10: Translation sheet

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `apps/admin-dashboard/src/translations/{Sheet,SheetRow,SendDialog}.tsx`, `translationsApi.ts`, `sheet.test.tsx`. Modify `TranslationRoutes.tsx`, `routes.tsx` (`/restaurants/:rid/translations/:locale`, `translation.review`), i18n.

**Interfaces:** Consumes the Task 4 and Task 6 endpoints and `GET /api/admin/review-assignees`.

Behaviour:
- Language tabs; a line saying who approves the language; filters with counts: All, Missing, Draft, Checked, Waiting, Changes requested, Outdated, Approved; a notice "n items wait for English approval".
- A row shows the English beside the translation fields (only fields the English has; one input per ingredient beside its English word), the state, and the comment when changes were requested. An outdated row shows the approved text and "Still correct".
- Save per row. Then "Mark as checked" (restaurant languages) or "Approve" (Menuly languages), per row and "all complete rows (n)". Both are disabled while the row has unsaved text. "Discard" per open row, after a confirmation. A Platform Owner also sees "Approve my translation" in the restaurant's languages, on rows only they edited. In the restaurant's languages "Send for approval (n)" opens the dialog (title prefilled, assignee) and then links to the request.
- A 409 `source_changed` or `version_conflict` reads the row again, keeps the typed text and shows the new English. Leaving with unsaved text asks first.

- [ ] **Step 1: failing tests:** `only fields the English has`; `typed text survives a source change`; `mark as checked disabled with unsaved text`; `Menuly language shows Approve, restaurant language shows Send`; `still correct on an outdated row`; `discard asks first`; `approve my translation only for the sole editor with the capability`; `approve all sends each hash`; `send names every checked translation and at most 300`; `filters count`; `wrong script error at its field`; `translated inputs carry lang`; `empty menu`; route tests for Support and Photographer.
- [ ] **Step 2–4:** FAIL → implement → PASS; browser check at 360 px, tablet and desktop, both UI languages, axe, with a 100-item menu; `pnpm check`.
- [ ] **Step 5:** commit `feat(admin): the translation sheet (D-64)`; push.

### Task 11: Translation requests in the review screen

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `packages/approvals/src/TranslationDiff.tsx`, `translationReview.test.tsx`. Modify `ReviewScreen.tsx`, `ReviewList.tsx`, `reviewFixtures.tsx`, `apps/admin-dashboard/src/reviews/Queue.tsx`, i18n.

**Interfaces:** Consumes `locale` and `translations` of Task 6. Produces `<TranslationDiff source live proposed locale />`.

Behaviour: an entry shows the English and the proposed text; when a translation was approved before, its text too. Approve, Request changes and "Approve all" work as for items, with the evidence fields in the admin dashboard; there the screen checks `restaurants.translation.approve` for a request with a locale. "Record the restaurant's approval" (`content.external_approval.record`) records an approval given outside the app for the pending translations, with T8's evidence fields and the person who agreed. A target set aside with `source_changed` reads "The English changed; a new translation will be sent". The list and the queue name the language. Item requests look and behave as before.

- [ ] **Step 1: failing tests:** `shows English beside the proposal`; `shows the earlier approved text when there is one`; `approve all sends every pending translation with its hash`; `comment on one entry`; `source changed is explained, with no buttons`; `records an external approval`; `external approval hidden without the capability`; `queue shows the language`; the existing item review tests pass unchanged.
- [ ] **Step 2–4:** FAIL → implement → PASS; browser check at 360 px and desktop, both UI languages, axe; `pnpm check`.
- [ ] **Step 5:** commit `feat(web): approve translations in a review request (D-51)`; push.

### Task 12: Journeys and documents

**Model:** Sonnet 5.6, `medium`.

**Files:** Create `e2e/journeys/translations.spec.ts`. Modify `e2e/lib/db.ts` (seed approved English; `resetState` clears `translations` and `restaurant_language_approvers` and restores the seeded `vocab_labels`, with the new triggers), doc 02 E8, doc 03 §5 module list, doc 04 §2 ("Outdated translation"), doc 06 rows T8a, T10 ("Required from T8a": the restaurant description as a translation subject), T11 ("Required from T8a": freeze `translation.Publishable` per locale; `enabled_locales`; only reviewed vocabulary labels), T12 ("Required from T8a": the public menu's interface words in the four languages with a Platform Owner's approval, D-114).

- [ ] **Step 1: journeys (desktop and 360 px, axe):**
  - `restaurant approves Kannada`: the Owner selects Kannada; a Menuly Admin translates two items and a category, checks and sends them; the Owner opens the emailed link signed out, logs in, approves two and comments on one; the admin corrects it and sends it again; the Owner approves all.
  - `Menuly approves Hindi`: a Menuly Admin translates, approves their own translation, and the Languages page shows the count.
  - `English change marks outdated`: the Owner saves and approves a new item name while a Kannada request is open; the request sets it aside; the Hindi row is outdated; "Still correct" approves it.
  - `fixed words`: a Platform Owner corrects one Tamil label and approves all.
- [ ] **Step 2:** run them and the journeys of "Landing pages changed" → PASS (environment: T8 handoff, "Traps found").
- [ ] **Step 3:** documents as listed; `make check`.
- [ ] **Step 4:** commit `test(e2e): translation journeys; docs for T8a`; push.

### Build-phase end checks

- [x] `make check` with `MENULY_TEST_DATABASE_URL` (check with `go test -v` that the database tests ran); `make migrate` and `make rlscheck` on a fresh database; every journey on Chromium; record results and anything not run in Progress.

## Exit check (doc 06 T8a) and evidence

| Item | Evidence |
|---|---|
| Language selection by the Owner or a Manager, audited | `TestSetApproverAudited`, `TestLanguageRoutesPermissionMatrix`; journey `restaurant approves Kannada` |
| Translation drafting and Menuly review | `TestSaveCreatesThenUpdates`, `TestCheckNeedsCompleteText`, `TestEditAfterCheckReturnsToDraft` |
| Per-language approval routing | `TestMenulyApproveRestaurantLanguageRefused`, `TestSendMenulyLanguageRefused`, `TestApproveAllTranslations`, `TestOnBehalfTranslationNeedsEvidence`, `TestApproveOwnTranslation`, `TestExternalTranslationApproval` |
| Outdated marking on English changes | `TestEnglishChangeMarksOutdated`, `TestNonTextChangeKeepsApproved`, `TestRevertedEnglishStaysOutdated` |
| English fallback | `TestPublishable` (what T11 may freeze; a missing entry shows English); the display is T11 and T12 |
| Category names, custom price labels | `TestCategoryRenameMarksOutdated`, `TestLabelTranslatedOncePerRestaurant` |
| Restaurant description | Moved to T10, where the description is created (founder, 2026-12-21) |
| Platform vocabulary translations | `TestApproveVocabulary`; journey `fixed words` |
| Isolation and permission suites green | `TestTranslationIsolation`, `TestTranslationRequestIsolation`, `TestForeignTranslationIsNotFound`, `TestTranslationRoutesPermissionMatrix`, `TestVocabularyPermission` |

## Progress

| Task | Status | Commit |
|---|---|---|
| Plan | Written and checked by `spec-reviewer` (28 findings, all handled in the plan); approved by the founder, 2026-12-21 | `76eee2d` |
| 1. Migration and decisions | Done: translation, catalog, content and authz tests, `make migrate`, `make rlscheck`, `make check` | `ec327fb` |
| 2. Translation rules | Done: `go test -race`, 15 s fuzz, `make check` | `65d372f` |
| 3. Language selection | Done: translation, audit, authz and httpserver tests, `make check` | `1ea5602` |
| 4. Draft, check, Menuly approval, sheet | Done: `go test -race` on `translation` (the reorder test failed with a deadlock under the earlier `MoveItem` lock order), `make check` with the database | `c692678` |
| 5. Outdated translations, publishable | Done: `go test -race` on `translation`, `content`, `catalog`, `audit`, `make check` with the database | `b2da470` |
| 6. Translation review requests | Done: `go test -race` on `content`, `make check` with the database | `44028a1` |
| 7. Emails | Done: `go test -race` on `notify`, `content`, `audit`, `cmd`, `make check` with the database | `fc12173` |
| 8. Platform vocabulary | Done: `go test -race` on `translation`, `audit`, `authz`, `httpserver`, `platform/db`; Vitest; `make check` with the database. The 360 px and axe check of the page runs in the Task 12 journey | `5934345` |
| 9. Languages screen | Done: Vitest, `make check`. The browser check runs in the Task 12 journey | `d93aa35` |
| 10. Translation sheet | Done: Vitest, `make check`. The browser check runs in the Task 12 journey | `4e32a05` |
| 11. Translation review | Done: Vitest, `make check`. The browser check runs in the Task 12 journey | `255f859` |
| 12. Journeys and documents | Done: 48 journeys on Chromium (desktop and 360 px, axe), `make check`; layout of the new screens looked at at 360, 768 and 1280 px in English and Kannada | `2ce7ae8` |
| Build-phase end checks | Done: `make check` with the database; `go test -v` showed 1481 test runs with one skip (`TestSMTPToMailpit`), which then passed against Mailpit; `make migrate` and `make rlscheck` on a fresh database (migrations through 00014, schema OK); 48 journeys on Chromium | `2ce7ae8` |
| Review and fixes | Done: see Review results. Final run: `make check` with the database and 48 journeys on Chromium | `c2b14c9`, `915f3bf` |

## Handoff

- **Goal:** T8a translations (doc 06 row T8a).
- **Status:** built and reviewed; all 12 tasks and the review fixes are committed and pushed. Not merged, not deployed; CI has not run.
- **Files changed:** migration `00014_translations.sql`; package `internal/translation` (rules, language selection, handlers, queries, store); `audit/events.go`, `httpserver/server.go`, `openapi.yaml`, `sqlc.yaml`, regenerated stores and `schema.d.ts`; tests in `translation`, `audit`, `authz`, `catalog`; docs 03, 04, 05, 07. Tasks 5 to 12 add `internal/content` (translation requests), `internal/notify` (review emails), `internal/catalog` (outdated marking), the platform vocabulary, the admin and restaurant screens, `@menuly/approvals`, the English and Kannada strings, `e2e/journeys/translations.spec.ts` and docs 02, 03, 04, 06 and 09.
- **Decisions made (implementation, within the plan):**
  - An item translation names a `source_revision_id`; the other subjects have none.
  - A draft's name is empty as NULL or 1 to the limit, and an ingredient may be `''` to keep its position; `Complete` treats it as missing.
  - A refused approver selection is logged as `edit.validation_failed` (`restaurant`). A selection has no version number, so it logs no `edit.conflict_detected`.
  - Each `Confirm` entry also names `source_sha256`, the English the person saw (409 `source_changed`), so "Still correct" never approves against English they did not see (D-11). Task 10 sends it.
  - A batch also locks the menu row (a category reorder locks categories in another order) and the categories its items are in.
  - A translation in a state that does not allow the action is 409 `translation_state`. Batch routes answer 204.
  - The sheet's reader is `LoadSheet` (`Sheet` is its type).
  - `translation.Lock` takes a decision's locks before anything is written; `translation.Approve` also reads the current English of its one row (409 `source_changed`).
- **Questions for the founder** (none blocks the step):
  - In a restaurant's language the Owner or a Manager has no "Still correct" button: the team confirms and they approve in a request. Should they have it (D-111 can be read either way)?
  - A new Save over an approved translation records only the saver as editor, as item drafts do, so the author of the carried text could approve it on the restaurant's behalf. Should earlier editors carry over?
  - Several review requests per language can be open at once. Does D-113 mean one at a time?
- **Commands and tests run:** `make check` with `MENULY_TEST_DATABASE_URL`: pass. `go test -v`: 1481 runs, one skip, passed separately with Mailpit. `make migrate` and `make rlscheck` on a fresh database: pass. `make e2e` on Chromium: 48 passed. Firefox and WebKit journeys, `make security-check`, `make go-vuln`, `make infra-check` and CI: not run (CI runs on a pull request).
- **Review results:** `security-reviewer`, `spec-reviewer` and `/code-review high` over `9facad1..2ce7ae8`. No tenant isolation, RLS or capability defect on routes. Fixed, each with a test that failed first: a malformed translation body answered 500 and logged body text; a batch was validated entry by entry before the 300 limit; the person who agreed outside the app was checked for `content.approve` only; drafts written for earlier English blocked bulk check and could not be saved again; an outdated translation whose English lost a field could not be saved; a refused "Still correct" and a refused send were not shown; send for an unknown language answered 409; a removed subject's heading was tagged English. Test gaps and document drift (docs 02, 03, 04, 09) are fixed. The fixes had no second review. claude-security: not listed for T8a (doc 13 §6.6).
- **Open issues and known limits:**
  - After a switch back to the T8 release and forward again, a pending translation of an archived item is not set aside: "Approve all" answers not found until the team cancels and resends that request.
  - An outside approval records every waiting translation; a partial one cannot be recorded.
  - The browser's back button does not ask before unsaved translation text is left.
  - A closed translation request shows the current English, not the English it was approved against.
  - The language counts and batch approval (up to 300 rows) are not measured.
- **Traps found:**
  - No Docker in the cloud container: `pg_ctlcluster 16 main start`, create a local superuser role and set `MENULY_TEST_DATABASE_URL`; without it the database tests are skipped. A restarted container stops the cluster.
  - `translations.submitted_at` cannot be cleared (Task 6 Send: `COALESCE`).
  - `translations_reopen_on_cancel` moves waiting translations back when a request is cancelled, so Task 6 `CancelReview` moves them itself before it updates the request.
- **Lessons:** none.
- **Next action:** the founder opens or asks for the pull request; CI runs there; after the merge and deploy, the next step (T9) starts with `/start T9`.
