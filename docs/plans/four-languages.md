# Four languages: implementation plan

## Now

- **Done:** the founder approved the plan and answered the invitation question (2026-12-23). Nothing is built.
- **In progress:** Build phase; Tasks 1 to 8 done. Task 9 waits for the AI menu reader to merge into main.
- **Questions for the founder:** none. An invitation email uses the language the inviter picks (option A).
- **Merge order (founder, 2026-12-23):** the AI menu reader changes the same text files and merges first. Merge `main` into this branch after that merge and **before** the build-phase end checks (Task 9). Never open or merge this task's pull request before it.
- **Traps:** our migration is 00025; 00020 to 00024 belong to the AI menu reader (doc 06 §1.1). `rowsWithoutCapability` quotes the language row of doc 04 §6.2 word for word. The style hash of the error pages is in `infra/instance/Caddyfile`: leave the `<style>` block as it is.
- **Database tests here:** no Docker daemon; start the local cluster (`pg_ctlcluster 16 main start`), give `postgres` a throwaway password and set `MENULY_TEST_DATABASE_URL`.
- **Next action:** Task 9 on Sonnet 5.6, `medium`, after the AI menu reader is merged.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (not a subagent-driven task, CLAUDE.md). The build runs on Sonnet 5.6 at the effort of each task's **Model** line; the founder sets `/effort` first. Steps use checkbox (`- [ ]`) syntax.

**Goal:** everyone uses both dashboards, the login screens and the emails in English, Kannada, Hindi or Tamil.

**Architecture:** the texts stay in `packages/i18n`, one file per area and language; Hindi and Tamil get the areas they lack and become selectable. `users.ui_locale` accepts the four codes and every email job composes in the reader's language through the existing `composeIn` pattern. The static error pages show all four languages at once, because they have no scripts.

**Tech stack:** as today; no new dependency.

**Spec:** doc 06 §1 (row Four languages); doc 02 FR-1.11; doc 04 §6.2; doc 05 §3 (`users`); doc 03 §9, §13; D-139, D-75, D-85, D-101.

## Global Constraints

- The repository is public: placeholders only in tests (`owner@example.test`, `Test Cafe`).
- Language codes and their order everywhere: `en`, `kn`, `hi`, `ta`. English is the fallback for an unknown value.
- Expand-only migration (D-75): the release on `main` today must still work on the migrated database.
- Claude writes all texts (D-139). Plain, polite, everyday words; the same term for the same thing in every area (reuse the wording of the eight areas already in four languages). `Menuly` stays in Latin letters.
- A placeholder stands alone: no Kannada or Tamil letter follows it, directly or after a space. In Hindi a postposition after a space is allowed, no letter directly after it.
- No text is cut or overflows at 360 px. No font file is added: system fonts with Noto Sans fallbacks.
- An email carries no menu text, price, comment or person beyond what it carries today. The `email.sent` event keeps the template name without a language.
- Never touch `release.yml` or `deploy.yml`. No `tofu`, no AWS command, no deploy.

## Review Focus

- A person who already has an account accepts an invitation in a browser set to another language: the language of their account must not change (today `accept` stores the browser's).
- `localStorage` or the account holds a code the page does not know: English, not a blank page.
- A Hindi or Tamil user requests a password reset from a browser set to English: the email is in the language of the account.
- Two people use one browser: the login of one never changes the language of the other's account.
- The language cannot be saved (offline): the screen still changes and says that the choice was not saved.
- The longest Tamil labels in the navigation, buttons and tables at 360 px.

## Design notes

**Approaches for the texts.** (a) Keep one TypeScript file per area and language, all in the bundle: what exists, type-checked, no new part. (b) Load a language when it is chosen: smaller download, but a loading and an error state before the login screen. (c) A translation service or library: a new dependency for no gain. Chosen: (a). Task 3 records the bundle's growth; (b) stays possible later behind `useT`.

**Language switch.** Four languages do not fit one toggle button. The switch becomes a native `<select>` labelled "Language" that shows each language in its own script (English, ಕನ್ನಡ, हिन्दी, தமிழ்), so a person finds theirs whatever is shown now. Same places as today: login screens, dashboard header, account page.

**Invitation language (founder, 2026-12-23: option A).** The invited person has no account, so no stored language.

| Option | What happens | For and against |
|---|---|---|
| **A. The person who invites picks it (chosen)** | The invite form gets "Language of the email", set to the inviter's own language. The email, the page it opens and the new account use it; the person can change it at any time | The inviter knows the person. One more field on the invite forms |
| B. The inviter's own language | No new field | Wrong for a Kannada-speaking cook invited by the Menuly team in English |
| C. All four languages in one email | No new field, always readable | A long email that looks like spam; the page it opens still has to guess |

A person who already has an account always gets the email in their own language, whatever is picked, and the inviter is not told so.

**Error pages.** Both pages show the message four times, each block with its own `lang`, English first. No script, no request header logic in Caddy.

**Not in this task:** the public menu (Public menu and QR), API problem texts (the screens word errors themselves), the native speakers' corrections (Wording fixes).

## Tasks

Commit and push after each task.

### Task 1: Hindi and Tamil texts, first half

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/i18n/src/{hi,ta}/<area>.ts` for: `language`, `common`, `auth`, `home`, `shell`, `members`, `restaurant`, `contacts`, `admin`, `settings`, `vocabulary`, `translation`; modify `areas.ts`, `areas.test.ts`.

- [x] Test first: add the 12 areas to `FOUR_LANGUAGE_AREAS` (the tests fail on the missing files); add `no letter follows a placeholder` to `areas.test.ts` for every listed area: Kannada `/\}\s?[ಀ-೿]/`, Tamil `/\}\s?[\u0B80-\u0BFF]/`, Hindi `/\}[\u0900-\u097F]/`. Reword an existing text that breaks it.
- [x] Write the texts, each file typed `Record<keyof typeof english, string>` like `hi/languages.ts`.
- [x] `pnpm --filter @menuly/i18n test`, format, lint.

### Task 2: Hindi and Tamil texts, second half

**Model:** Sonnet 5.6, `medium`.
**Files:** the same for `menu`, `item`, `allergen`, `prices`, `label`, `quick`, `rule`, `offers`, `view`, `actions`, `evidence`, `reviews`, `review`; create `hi.ts` and `ta.ts` (merges like `kn.ts`); delete `areas.ts`.

- [x] Tests first: the area tests cover **every** area found in `en/`, so a new area without its three files fails and the list is not needed; `each language is exactly the merge of its areas` for all four.
- [x] Write the texts, then the merges.
- [x] Correct the comments that name only English and Kannada, or D-28, D-103, D-104, in `packages/i18n`.

### Task 3: Four languages in the account and the types

One task, because the API type and the screens' type must widen together or the typecheck fails.

**Model:** Sonnet 5.6, `high` (sign-in, database rule).
**Files:** create `services/api/migrations/00025_ui_locales.sql`; modify `internal/identity/{handlers_auth,handlers_invitation}.go`, `openapi/openapi.yaml` (`UILocale`), the generated client; `packages/i18n/src/index.tsx`; `packages/auth-ui/src/{strings.ts,LoginScreen.tsx,AuthGate.tsx,LanguageSwitch.tsx,testing.tsx}`; `packages/approvals/src/format.ts`; doc 04 §6.2, `internal/authz/matrix_test.go`, doc 05 (`users` and the planned-changes row).
**Produces:** `identity.Locales = []string{"en", "kn", "hi", "ta"}`, used by `validLocale`; `type UILocale = "en" | "kn" | "hi" | "ta"`, `UI_LOCALES: readonly UILocale[]`, `OWN_NAMES: Record<UILocale, string>` = English, ಕನ್ನಡ, हिन्दी, தமிழ், `isUILocale(value: unknown): value is UILocale` in `@menuly/i18n`.

- [x] API tests first: `TestUILocaleFourLanguages` (login, `PUT /api/auth/me/ui-locale` and accept each store `hi` and `ta`; `fr` is refused with the same answer as today); `TestAcceptKeepsTheLanguageOfAnExistingAccount` (an active user with `ta` accepts with `ui_locale: "en"`: still `ta`).
- [x] Screen tests first: `useT shows Hindi and Tamil`; `an unknown language shows English`; `an unknown stored value is ignored`; `formatIst` with `hi-IN` and `ta-IN`, latin digits; `a login sends the language only when the person chose it since the last login`: user A (Tamil) logs out, user B (Kannada) logs in on the same browser, B's account stays Kannada.
- [x] Migration: drop the check constraint of `users.ui_locale` and add it again with the four codes, in one transaction.
- [x] `accept` stores `ui_locale` only when the account is new.
- [x] The switch marks its choice in localStorage (`menuly.ui_locale_chosen`); the login sends `ui_locale` only with that mark, and a successful login removes it. The language a signed-in account brings along is kept for the login screen without the mark. The test `sends the language chosen before login and goes to the second factor` sets the mark too. Update doc 03 §13.
- [x] The matrix row and the test read: `Choose dashboard UI language (English / Kannada / Hindi / Tamil, D-139): a per-user setting of every signed-in user, internal users included, not a capability (D-101)`. Delete the sentence of doc 04 §6.2 that says two are built.
- [x] `make migrate`, `make rlscheck`, tests of `identity` and `authz`, `pnpm api-client:check`, `pnpm typecheck`. Record the gzip size of both dashboards' scripts before and after under Evidence.

### Task 4: The switch and the remaining two-language spots

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/auth-ui/src/LanguageSwitch.tsx`, `packages/approvals/src/LanguagesScreen.tsx`, `shell.css`, `auth.css`, the `language` area, `packages/i18n/src/i18n.test.tsx`, `e2e/lib/{ui,db}.ts`, `e2e/journeys/ui-language.spec.ts`, the test helpers typed for two languages.
**Consumes:** `UI_LOCALES`, `OWN_NAMES`, `UILocale` of Task 3.

- [x] Tests first: `the switch lists the four languages in their own script and marks the current one`; `choosing Tamil changes the screen, localStorage and the account`; `a failed save keeps the language and shows language.save_failed`; `the languages screen shows a name once when the UI language is that language` (in Kannada: one "ಕನ್ನಡ").
- [x] Implement: `<label>` with `language.label` and a `<select>`, each `<option lang>`; remove `language.switch_to` in all four languages and where tests use it. `LanguagesScreen` uses `OWN_NAMES` of `@menuly/i18n` and shows it only when it differs from the translated name.
- [x] Fonts: `system-ui, "Noto Sans Kannada", "Noto Sans Devanagari", "Noto Sans Tamil", sans-serif` in both style files.
- [x] `it.each(["en", "kn"])` in `menu.test.tsx` and `quick.test.tsx` of `packages/menu-editor` runs over `UI_LOCALES`; `expectHome` (`locale === "kn" ? kn : en`) and `setUILocale` take any `UILocale`.
- [x] `git grep -nE '"en" \| "kn"($|[^ ]| [^|])' -- apps packages e2e` finds nothing.

### Task 5: Emails in the reader's language

**Model:** Sonnet 5.6, `medium`.
**Files:** `services/api/internal/notify/`: replace `invitation`, `password_reset`, `changes_requested`, `translation_changes_requested` `.txt` by `<name>.<locale>.txt` (16 files); delete `review_requested.txt`; `templates.go`, `authemail_job.go`, `review_job.go`, `queries.sql` (add `u.ui_locale` to `AuthEmailToken`, `ChangesRequestedEmailTarget`, `TranslationChangesEmailTarget`); regenerated store; tests.
**Produces:** `Compose(name, locale, to, link string)`, `ComposeReview(name, locale, to, link, restaurantName string, count int)`; every template exists in the four languages and goes through `emailLocale`.

- [x] Tests first: `TestEveryTemplateInFourLanguages` replaces `TestEmailsAreEnglishOnly` (each template and language: the link once, no `{` or `}`, four different texts, the script of the language in subject and body, `fr` gives English); `TestAuthEmailInTheUsersLanguage` replaces `TestAuthEmailIsEnglishWhateverTheUILocale` (a reset for a `ta` user is the Tamil template); the same for the two changes-requested jobs with a `hi` reader; `TestOldReviewEmailJobIsDropped`; counts 1 and 3 read correctly in each language; `email.sent` keeps `password_reset`.
- [x] Nothing sends `review_requested` since Roles and one Save (doc 06 §1.1 asks for its removal): remove the template, `ReviewSent` and its use in tests. The worker of `notify.review_email` stays for one release and ends an old queued job without sending.
- [x] `languageNames` becomes the name of each menu language in each email language.
- [x] The English texts do not change. Remove "English only (D-103)" from comments, `sender.go` and `e2e/journeys/restaurant-invitation.spec.ts`; update the email rows of doc 03 §9.

### Task 6: The language of an invitation

**Model:** Sonnet 5.6, `high` (accounts and tokens).
**Files:** `openapi.yaml` (`MemberInviteRequest`, `InternalUserInviteRequest`, the Owner invitation and `RestaurantCreateRequest.owner`: optional `ui_locale: UILocale`), `internal/tenancy/{members.go,restaurants.go,handlers_members.go,handlers_restaurants.go,queries.sql}`, `internal/identity/{internalusers.go,queries.sql}`, the handlers; `authemail_job.go`; the invite forms of both dashboards, `OwnerSection.tsx` and `Create.tsx` in `apps/admin-dashboard/src/restaurants/`; `e2e/lib/mail.ts` (`tokenLink` keeps an optional `&lang=[a-z]{2}`); `packages/auth-ui/src/InvitationAcceptScreen.tsx`; the text `members.invite.language` in four languages.
**Consumes:** `identity.Locales`, `Compose` with a locale.

- [x] Tests first (API): `an invitation stores the picked language on a new account and the email uses it`; `inviting again changes it while the person has not accepted`; `an active account keeps its language, and the answer does not differ`; `an Owner invited while the restaurant is created gets the picked language`; `without ui_locale the account is English` (also `menuly admin invite-platform-owner`); `fr is refused` (422).
- [x] Tests first (screens): `the form starts with the inviter's language and sends the picked one`; `the invitation page opens in the language of the link, and a wrong value is ignored`.
- [x] The link of an invitation gets `&lang=<code>` after the token, in the fragment. The page applies it before the first paint of the form and stores it as the browser's language. `useHashToken` still returns the token alone and clears the whole fragment.
- [x] No new event field: the language is not recorded.

### Task 7: Error pages and the list for the native speakers

**Model:** Sonnet 5.6, `medium`.
**Files:** `static/error-pages/{menu-unavailable,service-unavailable}.html`, `scripts/check-error-pages.mjs`, `scripts/list-texts.mjs`, `Makefile` (`texts-list`), `docs/12-prerequisites-and-launch-gates.md` (how to make the list), doc 03 (row Static error pages).

- [x] Check first: `check-error-pages.mjs` fails a page without one `<section lang>` for each of `en`, `kn`, `hi`, `ta`. Then write the texts. The `<style>` block stays as it is, so the hash in the Caddyfile holds; each page stays under 8 KB.
- [x] `make texts-list` writes `texts-for-review.csv` (ignored by git): area, key, English, Kannada, Hindi, Tamil, for all screen texts, emails and error pages. UTF-8 with a byte order mark, so a spreadsheet opens it correctly. The file is not committed: it is made again from the code when the speakers start.

### Task 8: Remove the retired capabilities

**Model:** Sonnet 5.6, `high` (permissions).
**Files:** `internal/authz/{capabilities,roles,authz_test,matrix_test}.go`, the constants' last uses, doc 04 or 06 where they are named.

**Release rule (D-75):** the server runs the release before Roles and one Save, which still uses these eight. The founder deploys Roles and one Save on its own before this task is deployed; after that a switch back from this task goes to a release that does not use them. If this task would be deployed first, leave Task 8 out and move it to Photos in doc 06 §1.1.

- [x] Test first: `TestNoRetiredCapabilityIsStored` (after `SyncSystemRoles` none of the eight is in `role_capabilities`) replaces `TestRetiredCapabilityStaysStored`; the test that they have no row and no route goes with them.
- [x] Remove the eight, `retiredAndHolders` and the field `Retired` when nothing else uses it. Delete the line "Four languages" of doc 06 §1.1 "Left by Roles and one Save".

### Task 9: `main`, journeys and end checks

**Model:** Sonnet 5.6, `medium`.

- [ ] **Wait for the AI menu reader to be merged**, then `git fetch origin main` and merge `origin/main` (no rebase, no force push). Resolve `en.ts` and `kn.ts` by keeping both sides' areas; `areas.ts` stays deleted, and its new areas go into `hi.ts` and `ta.ts`; write any Hindi or Tamil text it lacks; keep 00025 unless `main` holds a higher number (doc 06 §1.1); look for new `"en" | "kn"` types and one-language emails.
- [ ] `e2e/journeys/ui-language.spec.ts`: choose Hindi, then Tamil, on the login screen; log in; the fresh browser follows the account. `password-reset.spec.ts`: a Tamil user gets the Tamil email. `restaurant-invitation.spec.ts`: a person invited in Hindi reads a Hindi email and a Hindi page.
- [ ] Line wrapping: a journey opens login, home, members, menu, item, languages, reviews and account of the restaurant dashboard and restaurants, one restaurant and the review queue of the admin dashboard at 360 px in the four languages: `scrollWidth <= clientWidth`, axe passes. Look at the Tamil screenshots once.
- [ ] Documents: doc 03 (both dashboards, `auth-ui`), doc 06 line on every new screen and §5 (the limit in the exit check), `.claude/rules/frontend.md`, the Gotchas line of `CLAUDE.md`, the descriptions in the `package.json` files, D-28 in `openapi.yaml`: four languages, D-139.
- [ ] After the merge: `make check`; `make migrate` and `make rlscheck`; the journeys above and the ones the merge touched.

## Exit check

- [ ] Both dashboards, login, invitation and account screens in the four languages; the tests fail when a text is missing in one.
- [ ] The switch, the stored language and the migration.
- [ ] The four older emails that are still sent, in the reader's language; the one nothing sends is removed; the invitation as the founder decided.
- [ ] Both error pages in the four languages.
- [ ] Fonts and wrapping checked at 360 px.
- [ ] Doc 04 §6.2 and its test name the four languages.
- [ ] The retired capabilities are removed, or moved to a later task by the release rule of Task 8.
- [ ] The list for the native speakers can be made with one command.
- [ ] Known limit written in doc 06 §5: after a switch back to the release before this task, a user whose language is Hindi or Tamil cannot open the dashboard until the language is set back to English.
- [ ] `main` with the AI menu reader merged in before the final checks.

## Evidence

Planning: no check was run. `spec-reviewer` checked the plan: 9 findings, all accepted and worked in.

**Build.** Task 3: gzip size of the dashboards' scripts, before → after the four languages were bundled: restaurant 134,844 → 160,346 bytes, admin 141,951 → 167,477 (about 25 KB more each).

**Decided while building.** The language switch marks a choice for the next login only when nobody is signed in; signed in, the account takes it at once, and a left-over mark would carry it to the next person on a shared browser. A full stop of Hindi (।) after a placeholder is punctuation, so the placeholder rule allows it. No Kannada or Tamil word follows a name or number in an email either, so six emails that already had both languages were reworded too. An invitation link's language is nobody's choice: the next login does not send it, and it replaces a left-over choice mark. Inviting again without a language keeps the one already stored. The tests of the removed capabilities went with them. The old review email job kind is removed in Publishing (doc 06 §1.1).

**Checked before the merge of `main` (2026-12-23, Tasks 1 to 8):** `make check` passed with the database tests; all browser journeys passed (46, Chromium desktop and mobile; Firefox and WebKit not run). Task 9 runs them again after the merge.
