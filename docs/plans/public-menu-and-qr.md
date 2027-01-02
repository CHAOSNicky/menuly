# Public menu and QR: implementation plan

> **For agentic workers:** use superpowers:executing-plans, one task at a time, on Sonnet 5.6 at the effort the task names. Steps use checkboxes (`- [ ]`).

**Goal:** a customer scans the restaurant's QR code and reads its menu, in the languages the restaurant picked, quickly also on a weak signal.

**Specification:** doc 06 §1 (row and "Left by" lists), doc 02 E10, E11, §6; doc 03 §4, §7.3; doc 05 §3.8; doc 08 PB-2, QR-1 to QR-5; doc 09 §4.8, §5.4, §9. The register wins: D-02, D-03, D-04, D-14, D-32, D-34, D-38, D-53, D-54, D-65, D-92, D-96, D-114, D-121, D-139, D-144.

## Now

- **Phase:** Review finished; pull request 50 is open.
- **Next action:** pull request 50 is open; CI green, the founder's own try (Exit check); then delete this file.
- **Checks:** passed: the Go tests (uncached, with database and storage), `make infra-check`, `make security-check` and all browser journeys in Chromium (124 passed, 38 skipped by design) after the review fixes. After the font change, which touches no Go code: `pnpm check`, `make secrets-scan`, and the journeys `menu-budget`, `menu-designs` and `public-menu` at 360 px and the last two on desktop. The migration is unchanged since `make migrate` and `make rlscheck` passed. Firefox, WebKit and CI: not run.

## For the founder

| Point | Recommendation |
| --- | --- |
| Contact address on the main website and in the privacy notice (D-54). It is public, and the mailbox must exist before the deploy | Answered: the address on the main site; the mailbox is created |
| An address that no restaurant has, such as a typing mistake: FR-10.1 promises a "menu not found" page, but such an address gets no certificate, so the browser shows its own error | Answered: show the "menu not found" page, with one certificate for all restaurant addresses (D-201). A task of its own after this one |
| Do the menu's fixed interface words ("Price on request", "Sold out") need a Platform Owner's approval in the dashboard, like the diet and allergen words (D-114)? | Answered: no approval in the dashboard (D-200) |

Task 6 uses the contact address.

## Global Constraints

- The repository is public: placeholders only (`Masala Dosa`, `owner@example.test`).
- **Migration 00062 only**, expand-only (D-75): the release on `main` keeps working on the migrated database.
- The public path reads through `app_public` only, with column grants.
- **A diner's phone keeps nothing** for reading the menu: no cookie, no local storage (doc 09 §9). No event about a dish, category or language (D-23).
- Restaurant text is escaped text everywhere, in the Go page too (`html/template`). No raw HTML, no inline script or style.
- `/internal/*` stays unreachable from outside; `make infra-check` proves it for both Caddyfiles.
- Every new text exists in English, Kannada, Hindi and Tamil. Every view has loading, empty and error states and an axe run at 360 px and desktop in the task that builds it.
- Every endpoint: a route rule, `openapi.yaml`, `openapitest.Check`, an isolation test and a permission test for each role that must be refused.
- No change to `release.yml` or `deploy.yml`. No AWS command, no deploy.
- Doc 04 §6 rows are read by a Go test: after editing them run the Go tests with `GOFLAGS=-count=1`.

## Review Focus

1. **A printed code outlives everything:** the address changes, the design changes, the menu pauses; the same code still opens the right page. Test: Task 1 `TestCodeSurvivesChanges`.
2. **A search engine asks for a paused, unpublished, test or switched-off menu:** each answer says `noindex`. Test: Task 4 `TestRobots`.
3. **A dish named `</script><img src=x onerror=alert(1)>`:** it is shown as text in the page before the script runs, in the title and in the link preview. Test: Task 4 `TestPageEscapes`.
4. **The script or the menu's answer never arrives:** the diner still reads dishes and prices. Tests: Task 5 `keeps the plain menu`, Task 7 journey without JavaScript.
5. **Back on the phone after opening a dish and a "Pairs well with" dish:** one press returns to the list, the next leaves the page. Test: Task 5.

---

## Design notes

### Approaches considered

- *The page before the script runs (D-32):* (a) a Node server that draws the design: a second runtime on a small instance, ruled out in doc 03 §16; (b) HTML files written by the worker at each change: one per language, all stale after a release changes the script's name; (c) the API fills the built `index.html` from the live snapshot on each request. **(c):** always the current menu and the current release, no new store. The design itself is still drawn by the app.
- *Getting the menu's data early:* (a) JSON inside the page; (b) a `preload` of the answer the app asks for. **(b):** the answer loads beside the script instead of after it, and the browser's cache and the ETag keep working.
- *The restaurant's code:* (a) a table `qr_codes` with revoked codes, as doc 05 draws it; (b) a column on `restaurants`. **(b):** the code is permanent (FR-11.3), so there is nothing to revoke, and no restaurant can be without one, also one that an older release creates.
- *Remembering the language:* (a) a cookie; (b) the address (`?lang=kn`). **(b):** nothing is stored on the phone, a reload keeps the language, and the server can write the first page in it. A new scan starts in English.

### Calls made in this plan

1. **English first, then the diner chooses** (FR-10.8 says "manual"). The phone's own language is not used.
2. **The plain menu appears after one second** if the design is not there yet, by a CSS delay. On a good connection nobody sees it; on a weak one, or without the script, it is the menu: restaurant name, categories, dishes with diet word, price, offer and "Sold out", tax note, allergy line. No descriptions and pictures, to stay inside the page budget.
3. **Search engines** see a menu only when the restaurant is active, has a live menu, is a real restaurant (`kind = 'pilot'`) and has the setting on. Everything else is `noindex`, as a tag and as the header `X-Robots-Tag`.
4. **The setting** "Show in search engines" stands on Menu settings, for whoever sets the tax display (Owner, Manager; the team with a recorded request, D-144). It extends those two rows of doc 04 §6 and needs no new right. It acts at once, without a new version.
5. **An unknown or removed code** shows a small page in four languages ("This QR code is not in use. Please ask the staff.") instead of a technical answer. It names no restaurant.
6. **Share** uses the phone's own share sheet, else it copies the address. It shares the plain address.
7. **The dish page and Back:** opening a dish adds one step to the phone's history; a second dish replaces it. A dish has no address of its own.
8. **The dashboards** get a page "QR code" for every role (`qr.download`), and the team a section on the restaurant's page. The code works before the menu is live; the page then says that diners see "no menu yet".
9. **Privacy notice** at `menuly.co.in/privacy/`, one page with the four languages, linked from the menu's footer to the diner's language. Each later task that collects something (orders, phone numbers) adds its line.
10. **Strict content rules (CSP)** on restaurant hosts and the main site. The two dashboards get theirs with the launch gate "CSP on all hosts" (doc 12); that stays open.
11. **A restaurant address nobody holds** gets no certificate today, so the browser shows its own error (doc 03 §4). The not-found page is built in Tasks 4 and 5; the certificate that lets such an address reach it is a task of its own (D-201).
12. **Not built:** social links (no design shows them), a printable poster (FR-11.4: later), structured data for search engines.

### Data: migration 00062

```sql
ALTER TABLE restaurants
  ADD COLUMN qr_code text NOT NULL UNIQUE
    DEFAULT translate(left(replace(gen_random_uuid()::text, '-', ''), 12), '0189', 'ghij')
    CHECK (qr_code ~ '^[a-z2-7]{12}$'),
  ADD COLUMN search_indexable boolean NOT NULL DEFAULT true;
-- generated: listed_in_search = search_indexable AND kind = 'pilot'
GRANT SELECT (qr_code, listed_in_search) ON restaurants TO app_public;
GRANT UPDATE (search_indexable) ON restaurants TO app_tenant;
-- and a trigger BEFORE UPDATE OF qr_code that refuses a new value
```

The default is worked out per row, so existing restaurants each get their own. The first 12 digits of a version 4 UUID are random (48 bits). The code opens a public page, so it need not be secret. The trigger is needed because `app_platform` may update every column of `restaurants`.

### Routes

| Route | Who | Answer |
| --- | --- | --- |
| `GET /q/{code}` (main site) | anyone | 302 to `https://{slug}…/` for a restaurant's code, `/t/{code}` for a table's; `no-store`. Unknown: 404 with the page of call 5 |
| `GET /api/restaurants/{rid}/qr` → `{url}`; `GET …/qr/image?format=svg\|png[&download=1]` | `qr.download` | The image; with `download=1` as a file and one `qr.downloaded` event |
| The same two below `/api/admin/restaurants/{rid}` | `restaurants.access_all` | |
| `PUT …/menu-settings/search-indexing` (`search_indexable`, `version`), both dashboards | as `tax-display` | `{version}`; 409 `version_conflict` |
| `GET /api/public/page` (restaurant host; Caddy sends `/` here) | anyone | The first page: 200 live or paused, 404 without a live menu |

### Events (doc 09 §4.8)

`qr.downloaded` (`format`), `restaurant.search_indexing_changed` (`from`, `to`), log line `public.qr_redirected` (`kind`: `restaurant` or `table`, `restaurant_id`, `restaurant_status`, `status`; never the code, because a table's code opens that table). `qr.created` and `qr.revoked` leave the document.

### The first page

`apps/public-menu/index.html` gets three marked places; the build keeps them:

```html
<!--page:head--><meta name="robots" content="noindex" /><title>Menuly menu</title><!--/page:head-->
…
<div id="plain"><!--page:body--></div>
<div id="root"></div>
```

The API reads the built file on each request (about 1 KB; it is then always the file Caddy serves) and fills them:

- **head:** title "{name} · {Menu}", description (slogan, else description), `robots`, canonical address, preview tags (`og:title`, `og:description`, `og:image`: the cover, else the logo, as JPEG with a full address), `<link rel="preload" as="fetch" crossorigin href="/api/public/menus/{slug}?locale={lang}">`;
- **body:** the plain menu, the paused text, or the not-found text, and `<html lang>`.

`Cache-Control: no-cache`. **When something is wrong:** an address over its limit (a bucket of its own, the size of the menu's) gets the file as it is, and the app reads the menu by itself. When the database does not answer, the host check or the page says 503 and Caddy shows `menu-unavailable.html` (doc 03 §4, D-85). Today a 503 that the API itself sends reaches the visitor as it is, because `handle_errors` sees only Caddy's own errors. `serve` does not start in production without the built file.

**A restaurant that left** (`churned`) with a live menu shows the paused page (D-31, FR-13.7). The menu's answer says 404 for it today; page and answer both change to paused.

### Content rules on restaurant hosts and the main site

```
default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'
```

React sets styles through the DOM, which this allows. Fonts must stay files (`assetsInlineLimit: 0`). `static/site/upi-test/` has its own rules in the page and is served without this header.

Two CSP headers both apply, and the API puts `default-src 'none'` on all it sends. So the first page and the unknown-code page set their own CSP in Go, in place of the default, and Caddy sends the header only in the blocks that serve files.

### Privacy notice, English text

> **Privacy on Menuly menus.** Menuly shows this menu for the restaurant.
> **When you read a menu** you need no account, and we store nothing on your phone: no cookies and no tracking. Our server notes which page was opened, when, and the type of phone and browser. It does not store your network address (IP address). We use these notes to keep the service running and to count visits. They are deleted after 180 days.
> **If you work for a restaurant that uses Menuly,** we keep your name, your email address or phone number, and a record of your logins and changes, network address included, to run and protect the account.
> **Where:** on servers in Mumbai, India. We do not sell data and show no advertising.
> **Questions, or to have your data corrected or deleted:** nicky@menuly.co.in.

It claims no legal compliance (D-96). Task 6 checks each sentence against doc 09 §8 and §9 before it is published.

### Screens

```
QR code (dashboard)                     Menu footer (diner)
[ QR ]   Diners scan this to read       Prices include tax
         your menu. It never changes.   Please tell the staff about any allergy…
menuly.co.in/q/abcd…                    Diet and allergen details come from the
[ Download PNG ]  [ Download SVG ]      restaurant.
Open the menu                           Privacy · Powered by Menuly
For orders at a table, use the codes
under Tables.  (who may manage tables)
```

---

## Tasks

### Task 1: The restaurant's code

**Model:** Sonnet 5.6, `high`. **Files:** `migrations/00062_public_menu.sql`; new `internal/qr/` (`redirect.go` moved from `ordering`, `notfound.html`, `queries.sql`); `ordering/queries.sql`; `httpserver/server.go`; `audit/events.go`; docs 04 §7 item 10, 05 §3.2 and §3.8, 09 §4.8.

**Produces:** `qr.Redirect{Public *pgxpool.Pool; Origin func(slug string) string; Logger *slog.Logger}`; `qr.URL(origin, code string) string`.

- [x] Failing tests: `TestEveryRestaurantHasACode` (rows from before the migration, and an insert that does not name the column: all different, all in the pattern); `TestNobodyChangesACode` (`app_tenant` and `app_public` have no right to, the trigger refuses `app_platform`); `TestRestaurantCodeRedirects` (302, `/`, `no-store`); `TestTableCodeStillRedirects`; `TestCodeSurvivesChanges` (slug change, pause, design change); `TestUnknownCodePage` (404, HTML in four languages, same bytes for a malformed, an unknown and a removed code); `TestRedirectIsLogged` (fields as above, the code nowhere in the log).
- [x] Migration, `make migrate`, `make rlscheck`, `sqlc`, code. The page's style hash goes into its own CSP header; `scripts/check-error-pages.mjs` checks the page like the others.
- [x] Quick checks, commit, push.

### Task 2: Getting the code

**Model:** Sonnet 5.6, `medium`. **Files:** `internal/qr/{handlers.go}`; `platform/qrsvg` (reuse); `ordering/staff_handlers.go` (share the drawing); `openapi.yaml`, `api-client`; new `packages/publishing/src/QrCode.tsx`; `apps/restaurant-dashboard/src/{QrRoute.tsx,routes.tsx,RestaurantHome.tsx}`; `apps/admin-dashboard/src/restaurants/Detail.tsx`; `i18n` area `qr`; doc 03 §12.

**Consumes:** `qr.URL`. **Produces:** `<QrCode api rid live />`; `qrsvg.Write(w, content, format, fileName string, download bool) error`, used by both kinds of code. PNG is 2048 pixels wide.

- [x] Failing Go tests: each role of the restaurant reads and downloads; another restaurant 404; Photographer refused; `format` other than the two 422; one event per download and none for showing the image; the drawn code holds the URL.
- [x] Failing page tests: image with a text alternative, both downloads, the address, the "no menu yet" line, the Tables line only for `tables.manage`, load error with "Try again".
- [x] Start page: a link "QR code" beside the menu's address. Browser check at 360 px and desktop with axe. Commit, push.

### Task 3: Show in search engines

**Model:** Sonnet 5.6, `medium`. **Files:** `tenancy/menusettings.go` and queries; `catalog/{fastupdate.go,handlers.go}`; `authz/capabilities.go` and doc 04 §6 (the two row texts); `audit/events.go`; `openapi.yaml`; `packages/menu-editor/src/MenuSettings.tsx`, `menuApi.ts`; `apps/restaurant-dashboard/src/Notices.tsx`; `i18n` `settings` and `notices`; docs 05 §3.2, 09.

**Produces:** `tenancy.SetSearchIndexing(ctx, tx, rid, value bool, version int32) (from bool, newVersion int32, err error)`; `settings.search_indexable` in the menu read.

- [x] Failing tests: Owner and Manager change it, Staff 403; the team without a request after onboarding refused, with one saved and told to the Owner; stale version 409; no publication and no render; read-only restaurant refused; one event, whose values are `on` and `off`; the Owner's notice names the setting and the value in words, in four languages.
- [x] Page test: a tick "Show this menu in search engines such as Google" with its own Save and saved line, in the pattern of the tax setting. Commit, push.

### Task 4: The first page comes from the server

**Model:** Sonnet 5.6, `high`. **Files:** `internal/publicmenu/{page.go,page.tmpl,words.json,queries.sql}`; `authz/{routes.go,diner.go}`; `platform/config` (`PublicMenuDir`, `MENULY_PUBLIC_MENU_DIR`; default `/opt/menuly/current/web/public-menu` in production, `apps/public-menu/dist` elsewhere); `apps/public-menu/{index.html,vite.config.ts,public/robots.txt,src/page.css}`; `infra/instance/Caddyfile`, `dev/Caddyfile`, `dev/trial/{Caddyfile,start.sh}` (`MENULY_PUBLIC_MENU_DIR=/srv/public-menu`); `infra/scripts/check.sh`; `e2e/global-setup.ts`; docs 03 §4, §7.3, §10, 06 §1.1 (`/api/public/page` beside `/api/public/menus`).

**Consumes:** `publishing.Document`, `Document.In`. **Produces:** the access rule `authz.PublicPage`: `GET` on a restaurant host, `app_public` only; the slug comes from the host alone. `publicmenu.Page{Public *pgxpool.Pool; Dir, Origin string; Bucket *identity.Bucket}`.

Caddy, in all three files, before the general `handle`; the retired-address redirect stays first:

```
handle / {
	import host_check
	reverse_proxy 127.0.0.1:8080 {
		rewrite /api/public/page
		@down status 502 503 504
		handle_response @down {
			error 503
		}
	}
}
```

`host_check` is today's `forward_auth` block with the same three `@down` lines, shared by both handles. This shape was tried with Caddy on 2026-12-30: live, 404, 301, a 503 of either call and an API that is gone each gave the right page with one CSP header, except that a 301 below another path carried two (harmless, a redirect has no content).

The guard in `check.sh` accepts one more shape: a `reverse_proxy` whose rewrite is exactly `/api/public/page`. Its own test gets a second bad file (the same with `/internal/tls/allowed`), which must be refused.

- [x] Failing tests: `TestPageOfALiveMenu` (golden file; names, prices, offer, sold out, the preload address equal to what the app asks for); `TestPageLanguage` (`?lang=kn`; a language not picked gives English); `TestPageCSP` (exactly one CSP, equal to the one in the Caddyfile); `TestRobots` (live and on → indexable; off, paused, no live menu, churned, `kind` other than `pilot` → `noindex` in tag and header); `TestPageEscapes`; `TestPagePaused` (name only, nothing of the menu; the same for a restaurant that left, also in the menu's answer: the test in `handler_test.go` that expects 404 there changes to D-31); `TestPageNotFound` (404 without a live menu); `TestPageOfItsOwnHostOnly`; `TestPageWithoutDatabase` (503); `TestServeNeedsThePageFile`; `TestPageOverTheLimit`; `TestPageMarksExist` (the source `index.html` has each mark once); `TestUnconfirmedDietIsNotProvided` for the plain menu.
- [x] `robots.txt` allows everything: `noindex` works only on a page a search engine may read. All other paths of the app stay `noindex` from the file.
- [x] Through Caddy, in `make infra-check` with a stand-in for the API: a 503 of the host check and of the page both show `menu-unavailable.html`; a retired address still answers 301.
- [x] CSP header in the three Caddyfiles; `check.sh` compares instance and dev. `dev/Caddyfile` also compresses like production, so that weights can be measured.
- [x] `make infra-check`; the existing Chromium journeys that open a restaurant host. Commit, push.

### Task 5: Reading the menu

**Model:** Sonnet 5.6, `medium`. **Files:** `apps/public-menu/src/{MenuPage.tsx,ShareButton.tsx,Footer.tsx,language.ts,PausedPage.tsx,NotFoundPage.tsx,strings.ts,page.css}`; `packages/menu-render/src/{useOpenDish.ts,types.ts,strings.ts,ember/*,blossom/*,parts/*}`.

**Produces:** `MenuProps.phoneBack?: boolean` (only the diner's page sets it; previews in the dashboards leave the browser's history alone).

- [x] Failing tests, language: the picker offers the menu's languages; a choice reads `?locale=`, keeps the old menu on screen until the answer is there, sets `?lang=` and `<html lang>`; a failed read keeps the old language and says so; the last of two quick choices wins; a language already read is not read again; nothing is written to cookies or storage.
- [x] Failing tests, first page: `#plain` leaves when the design is drawn; `keeps the plain menu` when the answer or the design fails, with "The full menu did not load" and "Try again" above it; paused and not-found replace it.
- [x] Failing tests, dish page: phone's Back and "Back to menu" return to the list with the focus and place kept; a paired dish needs one Back; a reload with a dish open shows the list; Escape works.
- [x] Failing tests, the rest: share sheet, cancelled share is silent, copy with "Address copied"; footer with the privacy link in the diner's language, the allergen source line and "Powered by Menuly" linking to the main site (D-38); a menu whose dishes are all hidden says "There are no dishes to show right now. Please ask the staff." instead of the search text.
- [x] `sizes` for each picture place, measured in the browser at 360 px, so a phone takes the small file.
- [x] Paused and not-found pages in the design's calm look, in the four languages with the language names as switches (the paused answer does not say the languages, so all four are offered).
- [x] Look at both designs at 360 px, tablet and desktop in four languages; update the locked pictures only where the footer or header changed. axe. Commit, push.

### Task 6: The main website

**Model:** Sonnet 5.6, `medium`. **Contact address:** `nicky@menuly.co.in`. **Files:** `static/site/{index.html,privacy/index.html,404.html,site.css,favicon.svg}`; `infra/instance/Caddyfile`, `dev/Caddyfile`; `scripts/{check-error-pages.mjs,list-texts.mjs}`; docs 00, 03 §4.

- [x] Failing check first: `pnpm error-pages:check` also reads the site's pages: four language sections with the same number of texts, no script, no outside resource, one `h1` per section.
- [x] Start page: what Menuly is in two sentences, the contact address, the privacy link; no price, plan or customer claim (D-39, D-138). Privacy page as above, with `#en`, `#kn`, `#hi`, `#ta`.
- [x] `list-texts.mjs` also lists the site, `words.json`, the unknown-code page, `packages/menu-render/src/strings.ts` and the table page's texts.
- [x] Browser check at 360 px and desktop with axe. Commit, push.

### Task 7: Budgets and journeys

**Model:** Sonnet 5.6, `high`. **Files:** `e2e/journeys/{public-menu.spec.ts,menu-budget.spec.ts}`, `e2e/lib/bigMenu.ts`, `e2e/package.json` (`lighthouse`, pinned); docs 08 QR-4 (how it is measured), 09 (M12, §4.8, §5.3), 13 §2.7.

- [x] Journey: the Owner downloads the code; its decoded address opens the menu; switch to Kannada, reload, open a dish, phone's Back; the Owner changes a price and the diner sees it; indexing off → `noindex`; Menuly pauses → the paused page through the same code; the address changes → the same code still works.
- [x] Journey without JavaScript: dishes and prices are readable. Journey with every script blocked after the page: the same after one second.
- [x] Budgets with Lighthouse in the Chromium phone run only, on menus of 150 and 300 dishes in both designs, with pictures, through Caddy: LCP ≤ 2.5 s (slow 4G, mid-range phone), script ≤ 120 KB, answer ≤ 60 and 120 KB, all ≤ 300 and 360 KB, first pictures ≤ 100 KB. A failed budget fails the run. Three runs, the median counts. Weights in the other three languages are measured and written under Evidence. Each run writes a summary file, kept as a CI artifact. Keeping it in S3 (doc 09 M12) needs `release.yml`, so doc 06 leaves it to Monitoring, and doc 09 says so.
- [x] If a budget fails: first font weights, then the first picture's width, then a `modulepreload` of the design; measure before and after each.
- [x] Build end: `make check`, `make migrate`, `make rlscheck`, `make infra-check`, the touched journeys. Update docs 02 E10 and E11, 03, 06 ("Left by Public menu and QR"), 09. Commit, push.

## Exit check

Scan the test restaurant's code with an Android phone and an iPhone and switch the language (the founder, after a deploy or with the trial on a laptop). The scan matrix QR-1 and the check in the restaurant QR-2 belong to Launch checks.

## Evidence

- Task 1: the new tests failed first (no column, no page), then passed. The design change in `TestCodeSurvivesChanges` is a changed name, address and status: the code is a column that no design step writes. Migration 00062 follows 00060; 00061 stays free for a fix, and goose refuses it once 00062 is on a server, so a later migration takes 00063 or higher.
- Task 2: the Go tests and the five screen tests failed first. `qrsvg.Write` also takes the width, because the table codes stay 1024 pixels. The admin test fixture gained the new request.
- Task 3: `app_public` reads a generated `listed_in_search` (setting on, real restaurant) and not `kind`, so its column rights stay as narrow as before. `TestEveryWriterPublishes` lists the two new routes as changing no menu. Migration 00062 has a Down step, which the up and down test needs.
- Task 4: the preload and the app ask the menu without `locale` in English and with `?locale=` otherwise. The API builds a restaurant's address from a function, as the codes do. The Chromium journeys wait for Task 5, which takes the plain menu away once the design is drawn.
- Task 5: the designs draw the foot's two links and the source line themselves (`parts/Powered.tsx`, `MenuProps.siteUrl`), so there is no `Footer.tsx`; the site is the restaurant's address without its first label. The app's mount stands before the plain menu in `index.html`, so a line above it can say what is going on. A menu without any dish says so in the plain menu too. Looked at in Chromium at 360, 768 and 1280 px in both designs and the four languages, with axe and no sideways scroll: paused, not found, failed, and failed over the plain menu included; the phone's Back kept the place and the focus.
- Task 5: the journeys found the app's page and the server's plain menu on screen together for one frame; the plain menu now leaves before the app's page is painted (`useLayoutEffect`, also in `Menu`'s `onDrawn`), and `App.test.tsx` watches for it.
- Task 6: looked at at 360, 768 and 1280 px with axe. **The privacy notice's "Where" differs from the plan's text**, checked against doc 09 §9.2 point 9: the service's data is in Mumbai, and Menuly's notes of talking with restaurants are kept in Google Workspace, so the notice says both. The founder is told.
- Task 7, budgets as first measured (ember, 150 dishes, English): LCP 1.9 s, script 87 KB and answer 18 KB passed; all 2.0 MB and pictures 1.8 MB failed. The browser's lazy loading reaches far past the screen and along every row. Changed, measured after each: the diner's page asks for a picture only when it is within 100 px of the screen (`HoldPictures`); dish photos also get a 192 px picture for thumbnails (`media` renditions, doc 03 §8); the widest places say 85vw, so a phone takes 640 px and not 1280. Lighthouse's picture of the whole page is off, because it loads pictures nobody scrolled to.
- Task 7, budgets now (median of three; `menu-budget.spec.ts`, simulated slow 4G phone). Made-up pictures with grain: about 10 KB at 192 px, 20 KB at 320, 52 KB at 640, 120 KB at 1280.

| Design, dishes | LCP | All | Script | Answer | Pictures | Fonts | All in Kannada, Hindi, Tamil |
|---|---|---|---|---|---|---|---|
| Ember, 150 | 1.7 s | 280 KB | 87 KB | 18 KB | 82 KB | 83 KB | 314, 337, 302 KB |
| Ember, 300 | 1.7 s | 299 KB | 87 KB | 35 KB | 82 KB | 83 KB | 339, 362, 327 KB |
| Blossom, 150 | 1.7 s | 263 KB | 88 KB | 18 KB | 63 KB | 83 KB | 322, 365, 298 KB |
| Blossom, 300 | 1.7 s | 281 KB | 88 KB | 35 KB | 63 KB | 83 KB | 347, 390, 323 KB |

- Task 7: the answer in one extra language is 25 KB (150) and 48 to 49 KB (300), under 60 and 120 KB. The new journeys failed on the desktop run's leftover search setting until the reset between journeys restored it.
- Task 7, CI: `browser.yml` keeps the budget figures as an artifact; the Lighthouse run has not yet run on a CI machine.
- Build end: one older billing test still expected "not found" for a restaurant that left; it now expects the paused page with no menu (D-31). The 24 locked design pictures are unchanged.

### Review and close

Reviews: `/code-review` (medium, as the founder asked), `security-reviewer`, `spec-reviewer`. Every fix below has a test or an infra check that failed before it, unless it says otherwise.

- **Fixed, code review:** a failed deploy also puts the previous release's Caddyfile back (`test-menuly-deploy.sh`); the page for a code not in use carries one CSP header; Back after the phone's Forward closes a dish at once; HEAD on a restaurant's address answers; the paused page says when a language did not load.
- The server runs the `menuly-deploy` of the release before, so the first deploy of this release still switches back without the Caddyfile. No restaurant is live, so nothing more is built for it.
- **Fixed, security review (two low findings):** the web server's log leaves out printed codes; one address may scan 600 times a minute.
- **Fixed, specification review:** the plain menu has the privacy link and "Powered by Menuly" (golden page and journey); a scan while the database is down shows the "unavailable" page; documents 02 to 06, 08, 09, 12 and `infra/README.md` corrected.
- **Not changed:** the paused page has no foot, because it is neutral and shows no menu (D-04). The laptop trial has no "unavailable" page and its privacy link opens the dashboard: it is for trying ordering only. The main site's page titles stay English, because one page holds all four languages. `.claude/rules/frontend.md` still says "Lighthouse CI"; the founder decides about that file. A link from another site could record a false download of the code: it needs the restaurant's ID and changes nothing else.
- **Page weight in every language** (the founder chose smaller fonts with the same look): the budget journey holds all four languages to the limits. Two changes: the space of each Latin handwriting font is in a file of its own (0.5 and 2.4 KB), because a space between Kannada, Hindi or Tamil words loaded the whole font (44 to 50 KB); Devanagari is split into a file with the signs of Hindi and the published file, which loads only for another sign (`scripts/subset-fonts.py`). Restaurants write freely, so no letter or joined form was left out. 45,865 letter groups shaped with both fonts give the same outlines in both weights, and the 24 locked pictures pass as they are. At the top of the menu, where the slogan stands, the page differs from the one with the published fonts by at most 70 pixels. The picture tests also fail when the browser refuses a font.

| Design, dishes (limit) | English | Kannada | Hindi | Tamil |
|---|---|---|---|---|
| Ember, 150 (300 KB) | 281 | 265 | 274 | 253 |
| Blossom, 150 (300 KB) | 266 | 282 | 298 | 257 |
| Ember, 300 (360 KB) | 299 | 291 | 299 | 279 |
| Blossom, 300 (360 KB) | 284 | 307 | 323 | 283 |

- **claude-security, "scan changes"** (medium, this branch against `main`, 181 files): no findings; all nine readings returned.
