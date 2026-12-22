# 06 — Implementation Roadmap (Thin Release First)

Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Status:** planning document. Finished tasks, the current task and what runs in production: [`STATUS.md`](STATUS.md). Every task needs the founder's separate go-ahead. Short codes in code comments and old commits: the table at the end of [`STATUS.md`](STATUS.md). The plans of finished tasks are in git history (`git log -- docs/plans/`). Dates, sizes and sessions are estimates in [`STATUS.md`](STATUS.md) (D-142).

**Build order (D-29, D-142):** a working version first: the team creates the restaurant → the menu is entered or drafted by the AI menu reader → Menuly reviews and publishes → a diner scans a table's QR, orders, and gets a bill. The first restaurant opens after offline ordering, kitchen printing, WhatsApp bills, plans, monitoring and the rehearsal. The remaining Phase 1 features (§2) follow the pilot.

---

## 1. Thin-release tasks in dependency order

Each task lists what it depends on, the decisions and gates it relies on, and its exit check. Both dashboards and all emails exist in English, Kannada, Hindi and Tamil (D-139): every new screen, email, message, bill and ticket adds all four texts, written by Claude and checked by a native speaker before launch. The finished tasks have dashboards in English and Kannada and emails in English; Four languages adds the rest. Every task ships with migrations, OpenAPI updates, tests (including isolation and permission tests for new endpoints), domain events (doc 09) and documentation.

| Task | Depends on | Decisions and gates | Exit check |
|---|---|---|---|
| **Documents** | — | P1 only: founder approval of the documentation (scope in doc 12 §1.1) | Approved docs (P1) |
| **Accounts and domain** | Documents | None (actions P7, P8; Workspace with 2 seats, D-48) | AWS account with root MFA and IAM Identity Center; `menuly.co.in` registered and delegated to Route 53; GitHub repo settings and branch protection; company Google Workspace account (2 seats; groups `alerts@`, `admin@`, `support@`). No legal review in the pilot (D-96) |
| **Project setup** | Documents | — | Monorepo (pnpm workspaces + Go module), lint/format, docker compose (Postgres, S3-compatible object storage, Mailpit; SeaweedFS for local development and integration tests, **D-88**; AWS uses real S3), `/health/live` and `/health/ready` (D-84), static error pages and their check (D-85), private-key scan (D-87), CI running Go and TS tests, OpenAPI lint, RLS-coverage check, event-registry check |
| **Server setup** | Accounts and domain, Project setup | V1 before the first `tofu apply`; the founder activates the cost-allocation tags after it. Code in `infra/` | OpenTofu `bootstrap` (state bucket) and `production` stacks for D-95: VPC with one public subnet and the S3 gateway endpoint, security group 80/443 only; EC2 `t4g.small` (IMDSv2, hop limit 1, encrypted 30 GB gp3, termination protection) with Elastic IP; user data that installs PostgreSQL, Caddy, the services, timers and swap; EC2 recovery and reboot alarms; one private S3 bucket with prefix lifecycles; daily EBS snapshots (Data Lifecycle Manager); SSM Parameter Store keys; the `Menuly-Deploy` SSM document; Route 53 records and CAA; SES with DKIM, SPF and DMARC; the Lambda uptime check with EventBridge Scheduler and its alarm (D-92 item 1); SNS alerts; AWS Budgets at 33 USD (D-95); CloudTrail management events and `GetObject` on `logs/` (D-89); GitHub OIDC roles for release upload and production deploy. On the instance: Caddyfile (Let's Encrypt, on-demand TLS), systemd units, deploy, backup, restore, log upload, health watch and reboot-window scripts. Workflows: *Release* and *Deploy*. Checked by `make infra-check` without AWS |
| **Core platform** | Project setup, Server setup | None (journald logging; no Sentry in the pilot, application logs only, D-26 decided) | Config, structured JSON logging to journald, error handling, River jobs, `audit_logs` event registry with schema validation, DB roles + RLS helpers (with `pg_ident.conf` mappings for peer authentication, D-95), `restaurants.kind`, `release.deployed` event; the internal endpoint `GET /internal/tls/allowed` for Caddy's on-demand TLS (D-95); API graceful-shutdown deadline of 10 s, with a test (keeps deploy restarts short; validated in V6) |
| **Login and roles** | Core platform | D-41, D-41a, D-50, D-36, D-28 confirmed | Email/password login/logout, sessions with host-only `__Host-` cookies per app, CSRF (token + Origin + header), strict CORS allowlist, Host validation per route group, duplicate-cookie rejection, password reset, invitations, mandatory internal TOTP with recovery codes, optional TOTP for every restaurant user with the same code path (D-36), the Owner protected from removal or demotion by Managers (D-41), Platform Owner recovery procedure (≥ 2 Platform Owners, offline codes, audited), role/capability tables seeded per D-41 (Staff: availability and price capabilities) and D-41a (Platform Owner, Menuly Admin, Photographer, Support), internal access policy `all_restaurants`; `i18n` package with English and Kannada dashboard strings and a per-user UI language; isolation + permission suites green. **Required from the Core platform security review:** Caddy's access log drops the query string and the client IP (a `format filter` in `infra/instance/Caddyfile`) before any link with a token exists, and no token is ever placed in a URL query; the worker and the migration step read an env file that holds only the variables they need, not the API's keys (`session-key`, `totp-key`) or every other SSM secret in `menuly.env`, and `menuly-deploy`, `menuly-env` and `infra/README.md` are updated; the plan phase puts to the founder how the API stops holding `app_platform` (the OS user `menuly` maps to `app_tenant`, `app_platform` and `app_public`), or records the limit as accepted by the founder |
| **Restaurants and teams** | Login and roles | D-02 confirmed (3–40 characters, clean hyphens), D-40 | Admin creates restaurant (with `kind`) and slug (Menuly Admin only), slug change with permanent redirect and no reuse, reserved-word check; invites owner; owner accepts; the Owner or a Manager invites Managers and Staff; restaurant assignee; admin and restaurant dashboard shells. **Required from Login and roles:** the D-75 contract step: the `pg_ident.conf` line `menuly → app_platform` and `/etc/menuly/menuly.env` are removed (the API opens only `app_tenant` and `app_public`); member management by the Platform Owner and Menuly Admin (D-101 (e); the capability `restaurants.members.manage` is seeded, no route serves it); restaurant stores take a `db.Scope` with `RestaurantID` (RLS fails closed until then); `menuly seed e2e` writes slug history; one shared `App`, `Home` and `main` for both dashboards instead of near-duplicates; a link from Home to `/totp/enrol`; the API's `GET /internal/host-check` (Caddy `forward_auth` on restaurant hosts: `200` for a current slug, `301` to the current host for a retired one, D-02, D-95), moved here from Public menu and QR (founder, 2026-12-16): served to a loopback peer that carries a restaurant `Host` (not `LoopbackOnly`, since `forward_auth` sends the visitor's `Host`), never proxied from outside, with tests for both |
| **Menu editing** | Restaurants and teams | D-14, D-15, D-16, D-43, D-44 confirmed; FSSAI allergen list as decided; counsel check deferred until scaling (D-96) | One menu per restaurant; categories, items, price entries collection (1–6, amount > ₹0, label rule, standard and custom labels), price on request, tax display, availability, visibility, dietary class (veg/non-veg/egg) with Jain-friendly and Vegan attributes, allergen three-state with the FSSAI list; quick availability and price screen for Staff |
| **Approvals** | Menu editing | D-11, D-12, D-20, D-35, D-40, D-44 confirmed | Item revisions with content hashes, Owner or Manager "Save Changes & Approve" / "Save as Draft", submit for approval, review requests with assignee, per-target decisions, external approval recording with evidence (recorder ≠ approver; rejected for dietary and allergen changes, D-12), email notifications; offers as governed revision content (offer price entries, optional validity dates). **Required from Login and roles:** approval on behalf of the restaurant by the Platform Owner or Menuly Admin (D-101 (f)): an `approvals.approver_capacity` value for it and the rule that an internal approval without the restaurant's evidence is refused. **Required from Menu editing:** the database checks that `menu_items.approved_revision_id` names an `approved` revision of the same item (a trigger, or a composite foreign key on `(restaurant_id, item_id, id)`), since `app_tenant` can update the column (doc 04 §7 invariant 2) |
| **Menu translations** | Approvals | D-17, D-18, D-51, D-53 confirmed; D-25 confirmed (bake-off first; team drafts until then) | Language selection by the Owner or a Manager at onboarding (audited); translation drafting and Menuly review; per-language approval routing (restaurant-selected vs Menuly); outdated marking on English changes; English fallback; text translations for category names and custom price labels; platform vocabulary translations |
| **Roles and one Save** | Menu translations | D-115 to D-117, D-119, D-120; open questions 1 to 4 | One Save for the Owner and Managers; Menuly's review queue with accept and send back (comment required), also for the team's own entries; diet and allergen confirmation by an Owner or Manager, and unconfirmed values never public; approval on behalf, recorded outside approvals, evidence and the restaurant's translation approval no longer reachable, with the old rows kept readable (expand and contract, D-75); the restaurant picks the languages to show (`enabled_locales`); the role switches per restaurant, changed only by the Owner and the Platform Owner, enforced on the server and audited; open review requests and waiting revisions are migrated; the tables of doc 04 §6 and the test that reads them carry the new model, and doc 04 §6A is removed; `REVIEW.md`, `.claude/rules/` and `CLAUDE.md` name the new rules, with the founder's approval. **UPI test page** (specification: §1.2) |
| **AI menu reader** | Menu editing; the apply step needs Roles and one Save | D-137, D-25; open question 11 | The shared upload base that Photos reuses: presigned upload to quarantine, type, size and page checks, HEIC and PDF; the reader itself (photo or PDF, printed English, Kannada, Hindi and Tamil) run by the worker; the draft beside the source, with doubtful prices and names flagged; an English draft for a menu without English; a person accepts each row before it becomes an item; diet and allergen values never marked confirmed; a file is treated as data, so text in a menu cannot change what the reader does; the provider key only in the parameter store, a monthly limit, and clear errors when the provider fails; five real menus read and the accuracy recorded |
| **Four languages** | Menu translations; Roles and one Save | D-139 | Both dashboards, login, invitation and account screens in English, Kannada, Hindi and Tamil: Hindi and Tamil texts for every existing screen, the language switch, the stored user language (a migration widens the allowed values of `users.ui_locale`), fonts and line wrapping checked at 360 px, and the string-completeness tests; the five existing emails and the two "menu unavailable" pages in the four languages. An email is in the reader's own language (D-139). The plan puts to the founder which language is used for a person who has no account yet. The language row of doc 04 §6.2 and the test that quotes it name the four languages. A list of all Kannada, Hindi and Tamil texts for the native speakers' check |
| **Photos** | AI menu reader (upload base), Roles and one Save, Server setup (buckets) | D-22, D-21, D-30, D-40, D-66, D-99, D-116, D-119; V3 image benchmark | **Uploads only:** dish photos uploaded by the restaurant or the team, WebP + JPEG renditions, photo versions with their source stored but no source label, badge or list on screen (D-119), the integrity checklist, Menuly's review with accept and send back, rights confirmation with evidence for restaurant-supplied photos (D-22), service record with payment status, founder-exception records, private renditions on acceptance, originals and masters retained, previews in the dashboard plus expiring signed preview links |
| **Branding and menu designs** | Roles and one Save, Photos | D-37, D-52, D-116; template designs supplied by the founder's team (input) | Branding revisions (logo, cover, colours, font, template, description) and the restaurant's display name, with Menuly's review (D-116); `menu-render` package with the **first** template (the other is Second menu design), pairing its Latin font with tested Kannada, Devanagari and Tamil fonts; neutral graphic photo placeholder; offers section; contrast enforcement. **Required from Login and roles:** the design tokens replace the placeholder tokens of `@menuly/auth-ui` and the dashboards; the language switch label for Kannada (it reads "Kannada" in Latin script) is a product choice for the founder. **Required from Menu translations:** the restaurant description is a translation subject beside items, category names and custom price labels (same states and checks) |
| **Publishing** | Menu editing, Approvals, Menu translations, Photos, Branding and menu designs | D-04, D-20, D-31, D-42, D-46, D-93, D-94, D-116; open questions 2 and 12 | Baseline builder with diff + confirm (internal only, only content Menuly accepted, with diet and allergen details an Owner or Manager confirmed (D-117), approved translations frozen per locale, D-22 photo gate), public snapshot renderer with allow-list and schema, fast-update render from current baseline, rendition copy at publish, rollback, pause/resume with neutral paused page and read-only dashboard (D-04), `first_published_at` + trial dates (30 days), trial reminders, **automatic pause at day 30** (no extensions), closing of restaurant dashboard access after the recovery period, manual `churned` status, Menuly Admin reactivation (D-04, D-31), pilot restaurants on the standard trial (D-93, no pilot plan), item visibility as the restaurant emergency path (D-94), 7-day paid-lapse grace then pause (D-04), offer-window re-render job (D-20), cache headers (`max-age=30` with `ETag`; D-46: no CDN purge, corrections by fast update or rollback), published renditions written to S3 and the instance disk, with removal of renditions no published baseline references. **Required from Login and roles:** the dashboards' read-only state for a paused restaurant (the API already refuses changes with 403 `restaurant_read_only`). **Required from Approvals:** a fast price update that falls below an open or approved offer is refused or handled; the review screens show the read-only state of a paused restaurant. **Required from Menu translations:** freeze the translations of `translation.Publishable` per locale in the baseline; set `enabled_locales`; publish only reviewed vocabulary labels |
| **Public menu and QR** | Publishing | D-32, D-34, D-38, D-54 confirmed | SPA with pre-rendered fallback page; host resolution, not-found page, neutral paused page (`noindex`), landing, categories, offers section (original and offer price), item detail with price entries, laid out so that ordering can be added, dietary class and attributes, allergen states, tax note; manual language selector (EN/KN/HI/TA) with English fallback; per-restaurant indexing setting; footer "Powered by Menuly" mark; `menuly.co.in/q/{code}` redirect (`no-store`, logged); PNG/SVG downloads; placeholder main website, privacy notice and allergen note in the four languages (D-139); draft preview in dashboards. The old-slug `301` redirect is the host check built in Restaurants and teams; the public-menu bundle sits behind it. **Required from Menu translations:** the public menu's interface words (such as "Price on request" and the allergen-state sentences) in the four languages, public only after a Platform Owner's approval (D-114) |
| **Tables and ordering** | Roles and one Save; Menu editing | D-121 to D-126; open questions 1 and 6 | **Staff side:** tables with permanent, never reassigned QR codes and downloads; opening and closing a table; where orders go, per restaurant; orders taken by hand; the staff-first queue with the repeating alert; confirm, and cancel an item with a reason until the bill exists; waiter calls until "On my way"; cooking requests with the ready-made choices as fixed words a Platform Owner approves (D-114); prices fixed on the order line on the server. Until Publishing exists, staff order from the accepted menu. Tests: two phones ordering at once, a repeated send creates one order, another restaurant's table is 404 |
| **Kitchen screen** | Tables and ordering | D-128 | New, being made and ready, in the kitchen's language; free text shown as written; cancelled items shown; recovers by itself after a lost connection; usable on a cheap tablet; signed in with a Staff account |
| **Bills and payments** | Tables and ordering | D-129 to D-132, D-141; open questions 5 and 8; the CA's advice | GST number, FSSAI number (required), tax type and tax rate at onboarding; the three bill types; running numbers without gaps or repeats under concurrent billing and after a restore (open question 14); amounts in paise with one stated rounding rule; bill frozen when made; on-screen bill in four languages with tax words also in English; Download bill; Pay with UPI with the exact amount; mark paid by UPI, card or cash; the UPI test page removed |
| **Split bill** | Bills and payments | D-129; open question 7 | A restaurant switch; each phone pays for its own items; the parts add up to the table's total to the paisa; every part paid closes the table |
| **Delivery orders** | Bills and payments | D-134 | Entry by hand with the app's name; apart from table bills and never a GST bill; the day's sales with table bills and delivery shown apart |
| **Ordering on the diner's phone** | Public menu and QR; Tables and ordering; Kitchen screen; Bills and payments | D-121 to D-125, D-130 | The table's QR opens the published menu with a cart; price entry, quantity and cooking request; order status with "Waiting for staff"; call waiter; ask for the bill, see it, pay; a closed table cannot send straight to the kitchen; the plain QR stays browse-only; limits per phone and table against abuse; no login and no tracking cookie; the page-weight budget (D-92) still met |
| **Phone login** | Roles and one Save; WhatsApp setup with Meta | D-135, D-136; open questions 9 and 10 | Phone number and WhatsApp code; the email code (needs no Meta, so it can be built first); optional PIN; invitations to a phone number; existing restaurant users moved over with a way back; password login for restaurants ends only when every active user has signed in another way; codes stored hashed, single use and limited; the same answer for a known and an unknown number; the Menuly team's login unchanged |
| **Offline ordering** | Ordering on the diner's phone | D-127 | Waiting order kept on the device with its message; sends by itself within 5 minutes, asks after that; never sent twice; the table closed or a dish sold out meanwhile is explained; the staff tablet behaves the same; tested on Android and iPhone |
| **Second menu design** | Branding and menu designs | D-37 | The second template from the founder's screenshots, in all four scripts, with cart and order screens |
| **Owner report** | Roles and one Save; Publishing | D-118; open question 9 | Every change by others (who, what, old and new, when), daily or weekly, only when there are changes, in the Owner's language |
| **Kitchen printing** | Kitchen screen | D-128 | One 80 mm printer model that fetches tickets by itself; its own key per printer; tickets as images in Indian scripts; a ticket never lost or printed twice without a mark; a warning when the printer stops asking |
| **WhatsApp bills** | Bills and payments; WhatsApp setup with Meta | D-132, D-133 | Phone number with the agreement line; a link and the total only; a link that cannot be guessed and shows only that bill; numbers deleted 30 days after the bill by a daily job, with a test; failures shown to staff; the daily message limit watched |
| **On-site photo shoots** | Photos | D-66, D-22, D-41a | Photography jobs with schedule, assignee and the Photographer's access to assigned jobs only; edit rounds |
| **Subscription plans** | Ordering on the diner's phone; Bills and payments; the founder's plans and prices | D-138, D-93; open question 13 | Several plans as data, price changes that keep running subscriptions as agreed, a feature switched per restaurant, ordering off without losing open bills; the server refuses a feature that is off |
| **Wording fixes** | Every screen | D-139 | The native speakers' corrections are in |
| **Monitoring** | Core platform onward; completes after Ordering on the diner's phone | D-26 (application logs only) and D-48 (Workspace set up; plan and price verified by the founder, evidence with P10); D-49 working values (180 days / ≥ 3 years; counsel review before scaling, D-96) | Checklist in doc 09 §13 complete, extended to orders, bills, printers, WhatsApp messages and the AI menu reader: alarms tested, uptime check (D-92), on-instance check (`menuly-watch`), probe, reconciliation, traffic roll-up from the Caddy access logs, the class A event `migration.applied` recorded by `menuly migrate up` (doc 09 §4.10), weekly report job, Sheets workbook, GitHub templates, CloudTrail, break-glass procedure. |
| **Testing and rehearsal** | Every task before it, Monitoring | D-27: drills pass at RPO ≤ 1 h and RTO ≤ 4 h | Security pass incl. G3 cookie/CORS/Host tests, upload fuzzing, Dependabot and `govulncheck` findings triaged, performance budget on reference device, accessibility check, Playwright critical journeys including one full meal, k6 with a full restaurant ordering at once, load and stress tests, restore drills with measured RPO/RTO, failure drills (doc 09 §8), runbooks. Gates V2–V6 run in the **pre-launch rehearsal** on the production environment with test data (D-95; doc 10 §6). **Required from Login and roles:** measure the four or five database round trips before a handler and the session purge without an index at pilot size; the recovery-code check (up to 10 Argon2id computations) and the 503 `busy` path under load; rehearse the Platform Owner break-glass procedure (`infra/README.md`) and the identity daily jobs across restarts; SES delivery, the three env files and the access-log filter on the instance. **Required from Menu translations:** measure the language counts and batch approval (up to 300 rows). **Required from Restaurants and teams:** on the instance, the `pg_ident.conf` line `menuly → app_platform` and `/etc/menuly/menuly.env` are gone after the deploy (D-75); a retired slug answers `301` on a real restaurant host with an on-demand certificate through Caddy's `ask` call; when the host check answers 503 (database down), the visitor sees `menu-unavailable.html`, not the API's problem body |
| **Launch checks** | Testing and rehearsal | All gates V1–V7 passed with evidence (D-95); test data removed from the rehearsal; at launch, after V3, the 1-year no-upfront EC2 Instance Savings Plan for the confirmed instance size (D-92 item 2, D-95; no RDS reservation); D-27 settings applied (hourly dumps, daily snapshots); D-47 out-of-hours contact (founder by phone; alarm emails to a dedicated address with high-priority push on the founder's phone) tested; pilot terms (D-93: ₹0 for 30 days from each restaurant's first publication) recorded; the CA's advice on bills and the advice on phone numbers in hand (D-141); the other legal gates are done before scaling (D-96); Menuly's own privacy notice and allergen disclaimer published, without compliance claims | Production opened to pilot restaurants (deploys outside meal times (D-140) through *Deploy* with manual approval, SSM Run Command, D-75); all launch gates in doc 12 signed off |
| **Pilot** | Launch checks | — | Restaurants onboarded; weekly scorecards; final review when every restaurant has ≥ 4 weeks live from its own first publication (D-65) |

```mermaid
flowchart TD
  done[Finished tasks up to Menu translations] --> ro[Roles and one Save]
  done --> ai[AI menu reader]
  ro --> fl[Four languages]
  ai --> ph[Photos]
  fl --> ph
  ph --> br[Branding and menu designs]
  br --> pu[Publishing]
  pu --> pm[Public menu and QR]
  ro --> ta[Tables and ordering]
  ta --> ki[Kitchen screen]
  ta --> bi[Bills and payments]
  bi --> sp[Split bill]
  bi --> de[Delivery orders]
  pm --> od[Ordering on the diner's phone]
  ki --> od
  bi --> od
  ro --> lo[Phone login]
  od --> of[Offline ordering]
  br --> sd[Second menu design]
  pu --> re[Owner report]
  ki --> kp[Kitchen printing]
  bi --> wa[WhatsApp bills]
  ph --> sh[On-site photo shoots]
  bi --> pl[Subscription plans]
  od --> pl
  lo --> te
  sd --> te
  re --> te
  fl --> wo[Wording fixes]
  te --> wo
  wo --> la
  od --> mo[Monitoring]
  mo --> te[Testing and rehearsal]
  of --> te
  kp --> te
  wa --> te
  pl --> te
  te --> la[Launch checks]
  la --> P[Pilot]
```

### 1.1 Two sessions side by side **[R]**

Session 1 and Session 2 each have their own branch and their own pull request. Both are merged the same day, and each session starts from the merged `main`.

**Migration numbers.** `menuly migrate up` refuses a migration whose number is lower than one already applied. So the numbers follow the planned merge order across both sessions, not the session.

| Planned merge | Session 1 | Session 2 |
|---|---|---|
| 26 Dec | Roles and one Save: 00015–00019 | then AI menu reader: 00020–00024 |
| 27 Dec | Four languages: 00025–00026 | |
| 29 Dec | Photos: 00027–00031 | then Tables and ordering: 00032–00038 |
| 31 Dec | Branding and menu designs: 00039–00042 | then Kitchen screen: 00043–00044 |
| 2–3 Jan | Publishing: 00045–00051 | then Bills and payments: 00052–00058; Split bill: 00059–00060 |
| 4 Jan | Public menu and QR: 00061–00063 | then Delivery orders: 00064–00065 |
| 7 Jan | Ordering on the diner's phone: 00066–00069 | then Phone login: 00070–00075 |
| 8–10 Jan | Fixes: 00076–00078 | then fixes: 00079–00081 |
| 12–13 Jan | Offline ordering: 00082–00083 | then Kitchen printing: 00084–00086 |
| 13–14 Jan | Second menu design: 00087; Owner report: 00088–00089 | then WhatsApp bills: 00090–00093 |
| 16–17 Jan | Monitoring: 00094–00095; On-site photo shoots: 00096–00097 | then Subscription plans: 00098–00101; Phone login, if it moved here: 00102–00107 |
| 18–23 Jan | Fixes: 00108–00112 | then fixes: 00113–00117 |

- Unused numbers stay unused.
- **At every merge** the new files must be numbered above the highest number on `main`. A task that merges later than planned renumbers its unmerged files to the next numbers above it. If those belong to a task that is not merged yet, that task moves up in the same way at its own merge. A file that is already on `main` is never renumbered.
- A session never edits a migration of the other session.

**API sections** in `services/api/openapi/openapi.yaml`. Each new tag is a block of its own under `paths`; schemas start with the tag's word.

| Session 1 | Session 2 |
|---|---|
| Existing tags `members`, `restaurants`, `internal-users`, `catalog`, `content`, `translations` | New: `menu-import` (`/menu-imports`), `uploads` (`/uploads`; Photos only adds purposes) |
| New: `role-switches` (`/role-switches`), `reviews` (`/reviews`) | `tables` (`/tables`), `orders` (`/orders`, `/waiter-calls`), `kitchen` (`/kitchen`) |
| `photos` (`/photos`), `branding` (`/branding`) | `bills` (`/bills`, `/bill-settings`), `public-bills` (`/api/public/bills`: see a bill by its link), `delivery-orders` (`/delivery-orders`), `sales` (`/sales`) |
| `publishing` (`/publications`), `public-menu` (`/api/public/menu`), `qr` (`/qr`) | Existing tag `auth`, from Phone login on; new `messages` (`/messages`) |
| `public-ordering` (`/api/public/tables`, `/api/public/orders`, `/api/public/waiter-calls`, `/api/public/bill-requests`), `reports` (`/change-reports`) | `printers` (`/printers`), `plans` (`/plans`, `/features`) |

Before Phone login, Session 1 owns `auth` (Four languages widens the saved language there). An endpoint in the other session's section is asked for in the daily report, not added.

**Files both sessions touch** (capabilities, the event registry, the texts in `packages/i18n`, `docs/STATUS.md`, this document): each session adds one block of its own per task and does not reorder the rest. The second session to merge takes in `main` first and runs `make check` again. In the first task Session 1 splits the texts into one file per area.

**Stand-ins** where one session needs what the other has not built yet:

| Task | Needs | Until then |
|---|---|---|
| AI menu reader | The one-Save flow of Roles and one Save | Reads and checks drafts in its own tables; the step that creates items is built last, after Roles and one Save is merged |
| Photos | The upload base | AI menu reader builds it first; if it is late, Photos takes it over |
| Tables and ordering | Diners who send orders and waiter calls | Orders and calls created by a test command for test restaurants; the real senders come with Ordering on the diner's phone |
| Bills and payments, Split bill | The diner's screen | A small bill page opened by its private link, which staff show as a QR code. For the split, staff pick "Phone 1" or "Phone 2" on orders at a test restaurant |
| Tables and ordering, Kitchen screen, Bills and payments | The published menu | The accepted menu, read directly; switched to the published menu in Ordering on the diner's phone |

**Other documents.** Docs 03, 09 and 10 describe the design before D-115 to D-142. Where they differ, the register wins; each task updates its part of them in the same commit as its code. The names in doc 05 §3.13 are a starting point for each task's plan.

### 1.2 The UPI test page **[R]**

Built in Roles and one Save, removed in Bills and payments.

- A single static page on the main site's host, not linked anywhere and marked `noindex`. It works without login and without the API.
- Fields: UPI ID, name to show, amount (₹1 filled in). Nothing is filled in for the UPI ID, nothing is saved, and nothing is sent to Menuly.
- The Pay with UPI button opens a `upi://pay` link with the payee, name, amount, currency and a test note. Beside it: the same link as a QR code, and the link as text to copy.
- The page checks the UPI ID and amount, and says plainly that it is a test page and that a payment made with it is real.
- **What to record** for each phone: phone and browser, payment apps installed, which app opened, whether the amount and name were filled in, whether ₹1 went through, and any warning. Test Android Chrome, iPhone Safari and the browser inside a QR scanner app. Try a personal and a business UPI ID if both exist.
- The result decides how strongly the bill leads with the button. The counter stays the fallback in every case (D-130).

## 2. Remaining Phase 1 work (after pilot validation; order to be revisited with pilot findings)

| Stage | Content | Key decisions |
|---|---|---|
| L1 | AI translation drafts (translations themselves ship in Menu translations), after the provider bake-off | D-25 |
| L2 | The AI menu reader for Owners | D-137 |
| L3 | Remaining templates (3–5 in total), template configuration, search, filters with the platform taste-tag vocabulary, other featured sections | D-37, D-19 |
| L4 | Customer analytics beyond QR opens and visits (device-local first-visit flags for uniques; only after legal review) and the restaurant-facing analytics dashboard | D-23 |
| L5 | Payment gateway and recurring billing after pricing and terms are set; setup/photography packages; payment records beyond the manual pilot records | D-39 |
| L6 | Onboarding checklist UI, printable QR poster, SMS login codes after DLT registration, automatic import of delivery orders | D-134, D-135 |

## 3. Testing strategy

| Level | Tooling | Focus |
|---|---|---|
| Unit (Go) | `go test` | State machines (incl. automatic pause at day 30, paid-lapse grace, post-recovery state), review rules (nothing unreviewed public; diet and allergens confirmed by an Owner or Manager), role switches, order and table states, bill totals, tax and rounding, bill numbers, split parts, the 5-minute rule, snapshot allow-list, fast-update isolation from drafts, price entries, offer windows, allergen states, capability checks |
| Integration (Go) | PostgreSQL from the local stack or the CI service (`MENULY_TEST_DATABASE_URL`, one fresh database per test), SeaweedFS (D-88); S3 behaviour SeaweedFS may not match (presigned upload limits, conditional writes, versioning) is tested against real S3 in the pre-launch rehearsal (D-95) | RLS, transactions + events, jobs, rendition release at publish, isolation suite |
| Contract | OpenAPI lint, generated types, response validation in handler tests (`openapitest`) | API drift |
| Frontend | Vitest + Testing Library | Forms (one Save), cart, waiting order, templates, English, Kannada, Hindi and Tamil UI string completeness |
| End-to-end | Playwright critical journeys (D-77), mobile viewports | Create restaurant → enter menu → translations → photo → diet confirmation → Menuly review and publish → QR → public menu (each language) → open table → order → kitchen → bill → paid → Staff price/availability update → offer appears and expires → automatic pause page |
| Load | k6 (D-77) | Public menu API and dashboards on the production environment during the pre-launch rehearsal only (D-95) |
| Smoke | Smoke tests after each production deploy (D-77) | Health, login, public menu, QR redirect |
| Performance | Lighthouse CI | Public menu budget with a 150-item and a 300-item test menu (doc 08 QR-4; D-65) |
| Security | Upload fuzz corpus, authz matrix (incl. Staff can update prices and availability but cannot edit governed content, publish or accept changes, and that each role switch is enforced on the server; a diner's phone reaches only its own table and bill; Photographer and Support scopes), cookie/CSRF tests across subdomains, Dependabot, `govulncheck` (D-76) | |

## 4. Launch gates and prerequisites
Consolidated in [`12-prerequisites-and-launch-gates.md`](12-prerequisites-and-launch-gates.md).

## 5. Known limits accepted

- **Login and roles:** a Manager can tell from the member list that an invited email belongs to a Menuly team member or a disabled account (doc 03 §12). `internal.restaurant_accessed` may be recorded again after an API restart (the set is in memory). Whether access logs without visitor IPs meet the CERT-In log rule is a counsel question before scaling (D-96). A restaurant user cannot remove their own second factor or make new recovery codes; a Platform Owner resets it.
- **Restaurants and teams:** production cannot switch back to a release from before Login and roles (doc 10 §4.1). When the host check answers 503 (database down), Caddy may pass the API's problem body to the visitor instead of `menu-unavailable.html` (checked in Testing and rehearsal). `dev/Caddyfile` answers a current slug with a one-line page until Public menu and QR. The display name is edited from Branding and menu designs (D-105). The admin team list shows a blank role for a user with several roles.
- **Menu editing:** item archive, move and reorder have an API and no screen; there is no unarchive. The settings screen is reached from the home page only.
- **Approvals:** a review request that cannot be sent does not name the item that stops it. An email may be sent twice after a job retry.
- **Menu translations:** an approval given outside the app records every waiting translation of the request, never a part. A closed translation request shows the current English, not the English it was approved against. The browser's back button does not warn about unsaved translation text. After a switch back to the release before Menu translations and forward again, a waiting translation of an archived item blocks "Approve all" until the team cancels and resends the request.
