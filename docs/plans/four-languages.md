# Four languages: implementation plan

## Now

- **Done:** the plan is written. Nothing is built.
- **In progress:** Plan phase; the founder reviews the plan.
- **Questions for the founder:** which language an invitation email uses for a person who has no account yet (Design notes, "Invitation language"; recommendation: the person who invites picks it). Only Task 6 depends on the answer.
- **Merge order (founder, 2026-12-23):** the AI menu reader changes the same text files and merges first. Merge `main` into this branch after that merge and **before** the build-phase end checks (Task 8). Never open or merge this task's pull request before it.
- **Traps:** the AI menu reader may add a migration too: ours takes the next free number after `main` is merged in. `rowsWithoutCapability` quotes the language row of doc 04 §6.2 word for word. The style hash of the error pages is in `infra/instance/Caddyfile`: leave the `<style>` block as it is.
- **Database tests here:** no Docker daemon; start the local cluster (`pg_ctlcluster 16 main start`), give `postgres` a throwaway password and set `MENULY_TEST_DATABASE_URL`.
- **Next action:** the founder answers the question and gives the go; then Task 1 on Sonnet 5.6, `medium`.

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
- The language cannot be saved (offline): the screen still changes and says that the choice was not saved.
- The longest Tamil labels in the navigation, buttons and tables at 360 px.

## Design notes

**Approaches for the texts.** (a) Keep one TypeScript file per area and language, all in the bundle: what exists, type-checked, no new part. (b) Load a language when it is chosen: smaller download, but a loading and an error state before the login screen. (c) A translation service or library: a new dependency for no gain. Chosen: (a). Task 3 records the bundle's growth; (b) stays possible later behind `useT`.

**Language switch.** Four languages do not fit one toggle button. The switch becomes a native `<select>` labelled "Language" that shows each language in its own script (English, ಕನ್ನಡ, हिन्दी, தமிழ்), so a person finds theirs whatever is shown now. Same places as today: login screens, dashboard header, account page.

**Invitation language (open: the founder decides).** The invited person has no account, so no stored language.

| Option | What happens | For and against |
|---|---|---|
| **A. The person who invites picks it (recommendation)** | The invite form gets "Language of the email", set to the inviter's own language. The email, the page it opens and the new account use it; the person can change it at any time | The inviter knows the person. One more field on two forms |
| B. The inviter's own language | No new field | Wrong for a Kannada-speaking cook invited by the Menuly team in English |
| C. All four languages in one email | No new field, always readable | A long email that looks like spam; the page it opens still has to guess |

A person who already has an account always gets the email in their own language, whatever is picked, and the inviter is not told so.

**Error pages.** Both pages show the message four times, each block with its own `lang`, English first. No script, no request header logic in Caddy.

**Not in this task:** the public menu (Public menu and QR), API problem texts (the screens word errors themselves), the native speakers' corrections (Wording fixes).

## Tasks

Commit and push after each task.

### Task 1: The account stores four languages

**Model:** Sonnet 5.6, `medium`.
**Files:** create `services/api/migrations/000NN_ui_locales.sql` (next free number); modify `internal/identity/handlers_auth.go`, `openapi/openapi.yaml` (`UILocale`), generated client; `docs/05-database-design.md` (`users`), `docs/04-domain-model.md` §6.2, `internal/authz/matrix_test.go`. Tests: `handlers_auth_test.go`, `handlers_invitation_test.go`.
**Produces:** `identity.Locales = []string{"en", "kn", "hi", "ta"}`, used by `validLocale`; API schema `UILocale` with the enum `[en, kn, hi, ta]`.

- [ ] Tests first: `TestUILocaleFourLanguages` (login, `PUT /api/auth/me/ui-locale` and accept each store `hi` and `ta`; `fr` is refused as today, 422 or 400 by route); `TestAcceptKeepsTheLanguageOfAnExistingAccount` (an active user with `ta` accepts with `ui_locale: "en"`: still `ta`). Both fail.
- [ ] Migration: drop the check constraint of `users.ui_locale` and add it again with the four codes, in one transaction.
- [ ] `accept` stores `ui_locale` only when the account is new.
- [ ] The matrix row and the test read: `Choose dashboard UI language (English / Kannada / Hindi / Tamil, D-139): a per-user setting of every signed-in user, internal users included, not a capability (D-101)`. Delete the sentence of doc 04 §6.2 that says two are built, and the "added in Four languages" note of doc 05.
- [ ] `make migrate`, `make rlscheck`, tests of `identity` and `authz`, `pnpm api-client:check`.

### Task 2: Hindi and Tamil texts, first half

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/i18n/src/{hi,ta}/<area>.ts` for: `language`, `common`, `auth`, `home`, `shell`, `members`, `restaurant`, `contacts`, `admin`, `settings`, `vocabulary`, `translation`; modify `areas.ts`, `areas.test.ts`.

- [ ] Test first: add the 12 areas to `FOUR_LANGUAGE_AREAS` (the tests fail on the missing files); add `no letter follows a placeholder` to `areas.test.ts` for every listed area: Kannada `/\}\s?[ಀ-೿]/`, Tamil `/\}\s?[\u0B80-\u0BFF]/`, Hindi `/\}[\u0900-\u097F]/`. Reword an existing text that breaks it.
- [ ] Write the texts, each file typed `Record<keyof typeof english, string>` like `hi/languages.ts`.
- [ ] `pnpm --filter @menuly/i18n test`, format, lint.

### Task 3: Second half, and the languages become selectable

**Model:** Sonnet 5.6, `medium`.
**Files:** create the `hi/` and `ta/` files of the remaining areas (`menu`, `item`, `allergen`, `prices`, `label`, `quick`, `rule`, `offers`, `view`, `actions`, `evidence`, `reviews`, `review`), `hi.ts`, `ta.ts`; modify `index.tsx`, `areas.test.ts`, `kannada.test.ts`, `package.json` (description); delete `areas.ts`.
**Produces:** `type UILocale = "en" | "kn" | "hi" | "ta"`; `UI_LOCALES: readonly UILocale[]`; `OWN_NAMES: Record<UILocale, string>` = English, ಕನ್ನಡ, हिन्दी, தமிழ்; `isUILocale(value: unknown): value is UILocale`.

- [ ] Tests first: the area tests cover **every** area found in `en/`, so a new area without its three files fails and the list is not needed; `each language is exactly the merge of its areas` for all four; `useT shows Hindi and Tamil`; `an unknown language shows English`.
- [ ] Write the texts, then the merges and `index.tsx`.
- [ ] Correct the comments that name English and Kannada or D-28, D-103, D-104 in `packages/i18n`.
- [ ] Record the size of both dashboards' scripts (gzip) before and after under Evidence.

### Task 4: The switch and every two-language spot in the screens

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/auth-ui/src/{LanguageSwitch,strings,testing}.tsx|ts`, `packages/approvals/src/{format.ts,LanguagesScreen.tsx}`, `shell.css`, `auth.css`, the test helpers typed `"en" | "kn"`, the `language` area.
**Consumes:** `UI_LOCALES`, `OWN_NAMES`, `isUILocale`, `UILocale` of Task 3.

- [ ] Tests first: `the switch lists the four languages in their own script and marks the current one`; `choosing Tamil changes the screen, localStorage and the account`; `a failed save keeps the language and shows language.save_failed`; `an unknown stored value is ignored`; `formatIst` in `hi` and `ta` (`hi-IN`, `ta-IN`, latin digits as in the other two); `the languages screen shows a name once when the UI language is that language` (in Kannada: one "ಕನ್ನಡ").
- [ ] Implement: `<label>` with `language.label` and a `<select>`, each `<option lang>`; remove `language.switch_to` in all four languages. `LanguagesScreen` uses `OWN_NAMES` of `@menuly/i18n` and shows it only when it differs from the translated name.
- [ ] Fonts: `system-ui, "Noto Sans Kannada", "Noto Sans Devanagari", "Noto Sans Tamil", sans-serif` in both style files.
- [ ] No `"en" | "kn"` is left outside generated code: `grep -rn '"en" | "kn"' apps packages e2e` finds nothing.

### Task 5: Emails in the reader's language

**Model:** Sonnet 5.6, `medium`.
**Files:** `services/api/internal/notify/`: replace `invitation`, `password_reset`, `review_requested`, `changes_requested`, `translation_changes_requested` `.txt` by `<name>.<locale>.txt` (20 files); `templates.go`, `authemail_job.go`, `review_job.go`, `queries.sql` (add `u.ui_locale` to `AuthEmailToken`, `ChangesRequestedEmailTarget`, `TranslationChangesEmailTarget`); regenerated store; tests.
**Produces:** `Compose(name, locale, to, link string)`, `ComposeReview(name, locale, to, link, restaurantName string, count int)`; every template exists in the four languages and goes through `emailLocale`.

- [ ] Tests first: `TestEveryTemplateInFourLanguages` replaces `TestEmailsAreEnglishOnly` (each template and language: the link once, no `{` or `}`, four different texts, the script of the language in subject and body, `fr` gives English); `TestAuthEmailInTheUsersLanguage` replaces `TestAuthEmailIsEnglishWhateverTheUILocale` (a reset for a `ta` user is the Tamil template); the same for the three review jobs with a `hi` reader; counts 1 and 3 read correctly in each language; `email.sent` keeps `password_reset`.
- [ ] `languageNames` becomes the name of each menu language in each email language.
- [ ] The English texts do not change. Remove "English only (D-103)" from comments, `sender.go` and `e2e/journeys/restaurant-invitation.spec.ts`; update the email rows of doc 03 §9.

### Task 6: The language of an invitation

Written for option A. Another answer changes only this task.

**Model:** Sonnet 5.6, `high` (accounts and tokens).
**Files:** `openapi.yaml` (`MemberInviteRequest`, `InternalUserInviteRequest`, the Owner invitation: optional `ui_locale: UILocale`), `internal/tenancy/{members.go,queries.sql}` and the Owner invitation beside it, `internal/identity/{internalusers.go,queries.sql}`, the handlers; `authemail_job.go`; the two invite forms and `apps/admin-dashboard/src/restaurants/OwnerSection.tsx`; `packages/auth-ui/src/InvitationAcceptScreen.tsx`; the text `members.invite.language` in four languages.
**Consumes:** `identity.Locales`, `Compose` with a locale.

- [ ] Tests first (API): `an invitation stores the picked language on a new account and the email uses it`; `inviting again changes it while the person has not accepted`; `an active account keeps its language, and the answer does not differ`; `without ui_locale the account is English`; `fr is refused` (422).
- [ ] Tests first (screens): `the form starts with the inviter's language and sends the picked one`; `the invitation page opens in the language of the link, and a wrong value is ignored`.
- [ ] The link of an invitation gets `&lang=<code>` after the token, in the fragment. The page applies it before the first paint of the form and stores it as the browser's language. `useHashToken` still returns the token alone and clears the whole fragment.
- [ ] No new event field: the language is not recorded.

### Task 7: Error pages and the list for the native speakers

**Model:** Sonnet 5.6, `medium`.
**Files:** `static/error-pages/{menu-unavailable,service-unavailable}.html`, `scripts/check-error-pages.mjs`, `scripts/list-texts.mjs`, `Makefile` (`texts-list`), `docs/12-prerequisites-and-launch-gates.md` (how to make the list), doc 03 (row Static error pages).

- [ ] Check first: `check-error-pages.mjs` fails a page without one `<section lang>` for each of `en`, `kn`, `hi`, `ta`. Then write the texts. The `<style>` block stays as it is, so the hash in the Caddyfile holds; each page stays under 8 KB.
- [ ] `make texts-list` writes `texts-for-review.csv` (ignored by git): area, key, English, Kannada, Hindi, Tamil, for all screen texts, emails and error pages. UTF-8 with a byte order mark, so a spreadsheet opens it correctly. The file is not committed: it is made again from the code when the speakers start.

### Task 8: `main`, journeys and end checks

**Model:** Sonnet 5.6, `medium`.

- [ ] **Wait for the AI menu reader to be merged**, then `git fetch origin main` and merge `origin/main` (no rebase, no force push). Resolve `en.ts`, `kn.ts` and `areas.ts` by keeping both sides' areas; add its areas to `hi.ts` and `ta.ts`; write any Hindi or Tamil text it lacks; give our migration the next free number; look for new `"en" | "kn"` types and one-language emails.
- [ ] `e2e/journeys/ui-language.spec.ts`: choose Hindi, then Tamil, on the login screen; log in; the fresh browser follows the account. `password-reset.spec.ts`: a Tamil user gets the Tamil email. `restaurant-invitation.spec.ts`: a person invited in Hindi reads a Hindi email and a Hindi page. `expectHome` takes any `UILocale`.
- [ ] Line wrapping: a journey opens login, home, members, menu, item, languages, reviews and account of the restaurant dashboard and restaurants, one restaurant and the review queue of the admin dashboard at 360 px in the four languages: `scrollWidth <= clientWidth`, axe passes. Look at the Tamil screenshots once.
- [ ] After the merge: `make check`; `make migrate` and `make rlscheck`; the journeys above and the ones the merge touched.

## Exit check

- [ ] Both dashboards, login, invitation and account screens in the four languages; the tests fail when a text is missing in one.
- [ ] The switch, the stored language and the migration.
- [ ] The five older emails in the reader's language; the invitation as the founder decided.
- [ ] Both error pages in the four languages.
- [ ] Fonts and wrapping checked at 360 px.
- [ ] Doc 04 §6.2 and its test name the four languages.
- [ ] The list for the native speakers can be made with one command.
- [ ] Known limit written in doc 06 §5: after a switch back to the release before this task, a user whose language is Hindi or Tamil cannot open the dashboard until the language is set back to English.
- [ ] `main` with the AI menu reader merged in before the final checks.

## Evidence

Nothing was run: planning only.
