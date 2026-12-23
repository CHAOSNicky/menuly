# Roles and one Save: implementation plan

## Now

- **Done:** Tasks 1 to 14 are built; `main` with the table PIN is merged in; the code review, the security review and the spec review are done and what they found is fixed.
- **In progress:** the pull request.
- **Questions for the founder:** FR-14.1 asks for a list, across restaurants, of dishes whose diet details wait, and a log of all changes on request. This task has the diet list per restaurant only, and no task of the roadmap names the rest. Which task builds it?
- **Not checked yet:** the UPI page on a real phone (it needs a release); Firefox and WebKit journeys; the Kannada, Hindi and Tamil texts by a native speaker.
- **For Four languages:** the Kannada languages screen shows each language name twice.
- **Traps:** the restaurant row is locked first (`teamchange.Gate`), before review requests and items; `member_capabilities` is the only way to read a member's capabilities; a retired capability stays stored for one release; a team handler sets `Actor.Notify`, or the Owner gets no email.
- **Traps in tests:** the fixture's `Admin` database connection is one connection, never used from two goroutines; only `make go-test` checks for races.
- **Database tests here:** no Docker daemon; start the local cluster (`pg_ctlcluster 16 main start`), give `postgres` a throwaway password and set `MENULY_TEST_DATABASE_URL`.
- **Next action:** CI green on the pull request, then the founder merges it.

> **For agentic workers:** REQUIRED SUB-SKILL: use superpowers:executing-plans (this is not a subagent-driven task, CLAUDE.md). The build runs on Sonnet 5.6 at the effort of each task's **Model** line; the founder sets `/effort` first (doc 13 §6.6). Steps use checkbox (`- [ ]`) syntax.

**Goal:** an Owner or Manager changes the menu with one Save and no review by Menuly. The Menuly team prepares a new restaurant's menu, and an Owner or Manager approves it once. After that the team needs the restaurant's recorded request before it can save, and the Owner is told. The Owner switches what Managers and Staff may do.

**Architecture:** a new package `internal/teamchange` holds the rule "may the team save now?", the change requests and the list of changes told to the Owner; `catalog` and `translation` call it in the transaction of each change. The onboarding approval is a new kind of the existing review request. Role switches live in the database next to the role capabilities, behind one view that every reader of a member's capabilities uses.

**Tech stack:** as today. One vendored file for the UPI page (a QR encoder); no new package dependency.

**Spec:** doc 06 §1 (row Roles and one Save), §1.1, §1.2; doc 02 §4.3, E4, E6, E8; doc 04 §5.1, §5.3, §5.9, §6, §6A, §7 invariants 7, 12, 17, 18; doc 05 §2, §3.13; doc 09 §4.5 to §4.9; D-51, D-75, D-107, D-111, D-115 to D-117, D-119, D-120, D-126, D-139, D-143 to D-145, D-161, D-162.

## Global Constraints

- The repository is public: placeholders only in tests (`owner@example.test`, `Masala Dosa`).
- **Migrations 00015 to 00019 only**, expand-only (D-75). The release on `main` today must still work on the migrated database: no column, table, constraint value or stored capability it uses goes away.
- **Capability checks by name, never by role name** (invariant 12). Roles and switches are data in `internal/authz`.
- **Lock order:** restaurant row, review requests (ascending ID), the menu row, categories, items, translations (each ascending ID). Send and Approve take the menu row before the categories, as the reorder and the translations do.
- **The rule for the team** (`teamchange.Gate`), checked in the transaction of the change:

  | State of the restaurant | Team member | Result |
  |---|---|---|
  | Onboarding, no approval waiting | holds `restaurants.draft.edit` | saved; no change request |
  | Onboarding, no approval waiting | only price or availability capability (Support) | 403 `forbidden_capability` |
  | Onboarding approval sent and open | anyone | 409 `onboarding_approval_open`: cancel it first |
  | Onboarding ended | no change request named | 409 `change_request_required` |
  | Onboarding ended | another restaurant's, another person's or an old request | 409 `change_request_invalid` |
  | Onboarding ended | own request of the last 24 hours | saved, approved, told to the Owner |
  | Any | hide a category or a dish; set the restaurant's unavailable default to `hide` (D-107) | saved without a request; told to the Owner once onboarding ended |

- **Onboarding has ended** when `restaurants.onboarding_approved_at` is set or `status <> 'onboarding'` (doc 06 §1.1). Only the onboarding approval sets it. Publishing replaces this rule with the first publication.
- **The change request is named in the header `X-Menuly-Change-Request: <uuid>`** on every admin route that changes the menu. Restaurant routes ignore it.
- **Never in a log or an event:** `asked_by`, the note, menu text, prices beyond what today's events hold.
- **Diet and allergen details:** unconfirmed ones are never given to a reader as public values. `content.PublicDietary` is the only function that later tasks use to read them.
- Every endpoint: `authz.Routes`, `openapi.yaml`, `openapitest.Check`, an isolation test (foreign tenant 404) and a permission test for each role that must be refused. Every event has a closed schema and a line in doc 09.
- Every new text exists in English, Kannada, Hindi and Tamil (D-139), written by Claude. Every view has loading, empty and error states; the first axe run at 360 px and desktop belongs to the screen's task.
- Never touch `release.yml` or `deploy.yml`. No `tofu`, no AWS command, no deploy.

## Review Focus

1. **The Owner approves while something else changes the menu:** a Manager saves a dish, or Staff changes a price, between opening and pressing Approve. The approval is refused with "the menu changed, look again", never given to a menu the Owner did not see. Test: Task 7 `TestApproveAfterMenuChangeConflicts`.
2. **The team saves in the second in which the Owner approves:** the save happens before the approval and is refused because one is open, or after it and needs proof; it never slips through without either. Test: Task 7 `TestSaveRacesOnboardingApproval`.
3. **A team change touches the name or ingredients of a dish with confirmed allergens:** the old confirmation does not silently carry over. Test: Task 6 `TestIngredientChangeNeedsConfirmationAgain`.
4. **A Manager's session is open when the Owner turns a switch off:** the next request is refused, without a new login, and a missing database policy cannot make the switch look "on". Tests: Task 3 `TestSwitchOffRefusesNextRequest`, `TestSwitchReadInUserScope`.
5. **Many changes in a few minutes, or a mail failure:** the Owner gets one email with all of them, and none is lost when a change is saved while the email is being sent. Test: Task 9 `TestChangeDuringSendGoesToNextEmail`.

---

## Design notes

**Decided by the founder (2026-12-23)**

1. **Translating before the first approval (D-161).** Until onboarding ends, the team may translate its own English draft, only into the languages picked for that menu (`enabled_locales`). The Owner or a Manager approves the English and the translations together. A change of the English draft sends its translation back to be checked. After onboarding D-111 holds unchanged.

**Approaches considered**

- *Team rule:* (a) a check in each handler; (b) one gate called in the transaction of every menu change. (b) is chosen: the check and the change see the same state, and one table test covers every path.
- *Onboarding approval:* (a) a new table; (b) a new kind of review request. (b) is chosen (the roadmap asks for it): sending, targets, history and the queue exist. The cost is that old and new kinds share a table.
- *Switches:* (a) applied in Go where capabilities are loaded; (b) one database view. (b) is chosen: capabilities are read in Go, in the session query and in the email queries, and (a) would be forgotten in one of them.
- *Notices:* (a) read `audit_logs` as doc 05 suggests; (b) a small table `team_changes`. (b) is chosen: the API role can only insert into `audit_logs` today, and opening it to reads would expose every internal event of the restaurant to a faulty query.

**Calls made in this plan, approved with it by the founder (2026-12-23).** Notes 2 to 6 are D-162.

2. **One approval for the whole menu.** Approve covers everything that waits. "Ask for changes" takes a comment per dish or translation, at least one, and closes the request; the team corrects and sends again. Nothing is approved in part.
3. **While an approval waits, the team cannot change the menu.** It cancels the request first. The Owner, Managers and Staff can still change things; an Owner's Save on a waiting dish replaces the team's version.
4. **A change request lasts 24 hours and belongs to the person who recorded it.** So one call covers several changes, but an old request is no blank cheque.
5. **When a diet confirmation stays valid.** Only for the exact version that was confirmed (invariant 7). A new version keeps it only when nothing but the offer changed; after a team change of the name, description, portion, ingredients or diet details they show as "not provided" until confirmed again. An Owner's or Manager's Save confirms the details changed in it and those already confirmed on the version they edited; details the team entered and nobody confirmed need the tick.
6. **The Owner's notice:** every change shows in the dashboard at once. The email comes at most 11 minutes later and collects the changes of a 10-minute window. It names the dishes and what kind of change it was, and links to the dashboard; prices, notes and who asked are only in the dashboard. Managers see the list too (`audit.restaurant.view`); the email goes to the Owner only.
7. **All seven switches are shown,** with a note on the three for orders, bills and sales that they take effect when those parts are built. Hiding a sold-out dish belongs to "mark dishes sold out".
8. **Contact details, members and role switches are not the menu:** the team changes them without a change request, as today; they are audited.
9. **Requests open at the release:** sent ones can still be approved or commented on, dish by dish, and do not end onboarding. Unsent ones are cancelled. Versions in internal review move to waiting; the next onboarding approval takes in everything that waits and closes the old requests.
10. **The restaurant's own translation screens** come with Restaurant's own menu upload, as planned. Until then the team confirms "Still correct" and changes translations, after onboarding with a change request.
11. **The UPI test page** has its few texts in all four languages too (D-139), with a language choice on the page.
12. **"Hide" without a request means hiding a dish or category,** and the restaurant-wide default (D-107). The rule for one sold-out dish needs a request, like its availability.

**Routes** (relative to `/api/restaurants/{rid}` and `/api/admin/restaurants/{rid}`; "—": not in that group)

| Method and path | Restaurant capability | Internal capability |
|---|---|---|
| `GET /role-switches`, `PUT /role-switches/{key}` (`is_on`, `from`; 409 `version_conflict`) | `role_switches.manage` | `restaurants.role_switches.manage` |
| `POST /change-requests` (`asked_by`, `asked_via`, `asked_at`, `note`) | — | `restaurants.change_requests.record` |
| `GET /change-requests/current` (own, last 24 hours, newest first) | — | `restaurants.change_requests.record` |
| `GET /notices` (`cursor`, 20 a page) | `audit.restaurant.view` | — |
| `POST /items`, `POST /items/{iid}/revisions` (existing; the body loses `action` and `evidence`, gains `dietary_confirmed`) | existing; handler also `content.approve` | existing |
| `GET /dietary-confirmations` (what waits) | `content.dietary_attributes.set` | `restaurants.dietary_attributes.set` |
| `POST /dietary-confirmations` (1 to 300 of `revision_id`, `content_sha256`; internal also `confirmed_by`, `confirmed_via`, `confirmed_at`) | `content.dietary_attributes.set` | `restaurants.dietary_attributes.set` |
| `POST /onboarding-approvals` (send; optional `assigned_to`) | — | `review.request.send` |
| `POST /onboarding-approvals/{id}/cancel` (`version`) | — | `review.request.send` |
| `PUT /onboarding-approvals/{id}/assignee` (`assigned_to`, `version`) | — | `review.request.send` |
| `GET /onboarding-approvals/current` | `content.approve` | `restaurants.access_all` |
| `POST /onboarding-approvals/{id}/approve` (`menu_sha256`, `dietary[]`) | `content.approve` | — |
| `POST /onboarding-approvals/{id}/request-changes` (`comments[]` of `target_id`, `comment`) | `content.approve` | — |
| `PUT /languages` (`enabled`, `from`; 409 `version_conflict`) | `translation.languages.select` | `restaurants.languages.select` |

**Routes removed:** restaurant `revisions/{rev}/submit`, `approve`, `request-changes`; admin `revisions/{rev}/submit`, `internal-review`, `return`, `send`, `approve-on-behalf`, `request-changes`, `external-approvals`; admin `review-requests` POST, PATCH, `send`, `decisions`, `external-approvals`; `translations/{locale}/review-requests`, `approve`, `approve-own`; `languages/{locale}/approver` in both groups. **Kept for old requests:** both `review-requests` reads, the restaurant's `decisions`, the admin `cancel`, `withdraw`. The queue and the list of assignees stay and show onboarding requests too (D-40).

**Screens and what they must know**

| Screen | Needs |
|---|---|
| Item form (both) | the open draft or approved version, whether its diet details are confirmed, `onboarding: open \| waiting \| ended` from `GET /menu`; in the admin dashboard the current change request |
| Approve the menu (restaurant) | `GET /onboarding-approvals/current`: categories in order, dishes with prices, text and translations, diet details apart, `menu_sha256` |
| Home (restaurant) | an approval waits; number of unconfirmed diet details; the latest changes by Menuly |
| Role switches (both) | the seven keys with `is_on` and `available` |

Landing pages changed: the restaurant home and the admin restaurant page. Journeys rerun: `approval`, `translations`, `menu-entry`, `quick-update`, `restaurant-onboarding`, `admin-members`, `restaurant-invitation`, `ui-language`, `team`.

## File structure

```text
services/api/migrations/00015_role_switches.sql           # switches, their capabilities, member_capabilities view
services/api/migrations/00016_team_changes.sql            # request kind, onboarding end, change_requests, team_changes, approvals capacity
services/api/migrations/00017_dietary_confirmation.sql    # columns, backfill
services/api/migrations/00018_onboarding_approval.sql     # 'replaced' decision, open requests migrated
services/api/migrations/00019_enabled_locales.sql
services/api/internal/authz/{capabilities,roles,switches}.go
services/api/internal/tenancy/{switches,handlers_switches}.go
services/api/internal/teamchange/{gate,requests,notices,handlers}.go, queries.sql, store/
services/api/internal/content/{dietary,onboarding,onboarding_handlers}.go
services/api/internal/catalog/{catalog,items,fastupdate,handlers}.go
services/api/internal/translation/{languages,translations,decisions,handlers}.go
services/api/internal/notify/{team_changes_job,onboarding_job}.go, templates/<name>.<locale>.txt
packages/i18n/src/{en,kn,hi,ta}/<area>.ts
packages/menu-editor/src/{ItemForm,ChangeRequestBar,DietaryConfirm}.tsx
packages/approvals/src/{MenuApproval,LanguagesScreen}.tsx
packages/dashboard-shell/src/RoleSwitches.tsx
apps/restaurant-dashboard/src/{ApprovalRoute,DietaryRoute,NoticesRoute,RoleSwitchesRoute,RestaurantHome}.tsx
apps/admin-dashboard/src/restaurants/{Detail,SendMenu}.tsx
static/site/upi-test/{index.html,upi.js,qrcode.js}
e2e/journeys/{one-save,onboarding-approval,role-switches}.spec.ts
```

## Tasks

Rounds for the build (`/handoff` between rounds): **A** Tasks 1 to 4, **B** Tasks 5 to 7, **C** Tasks 8 and 9, **D** Tasks 10 to 12, **E** Tasks 13 and 14 and the end checks. For every task, "quick checks" means: the named tests pass, `make go-lint` or the package's lint and typecheck pass, `sqlc` output is current; then commit, push and tick the steps here. An API task also regenerates `packages/api-client/src/schema.d.ts` and, where it removes or changes a route, removes the client call and the control that used it in the same commit, so the front end always typechecks; the new screens follow in Tasks 10 to 12.

### Task 1: Texts in one file per area

**Model:** Sonnet 5.6, `medium`.
**Files:** create `packages/i18n/src/{en,kn}/<area>.ts` (area = the part of today's keys before the first dot), `packages/i18n/src/{hi,ta}/`, `areas.test.ts`; `en.ts` and `kn.ts` become the merge of their areas.
**Interfaces — Produces:** `FOUR_LANGUAGE_AREAS: readonly string[]` in `areas.ts`; `MessageKey`, `useT` and `UILocale` (`"en" | "kn"`) unchanged. Hindi and Tamil files are complete per area but not selectable before Four languages.

- [x] Write `areas.test.ts`: `every area listed in FOUR_LANGUAGE_AREAS has the same keys in en, kn, hi and ta`; `Hindi values are in Devanagari and Tamil values in Tamil script`; `placeholders match the English value`; `no key is defined in two areas`. Run `pnpm --filter @menuly/i18n test`: fails, no areas.
- [x] Move the texts without changing one value; the existing Kannada test stays as it is and passes.
- [x] Quick checks; `pnpm build` output of both dashboards contains no Hindi or Tamil text yet.

### Task 2: Capabilities and the permission tables

**Model:** Sonnet 5.6, `high` (permissions).
**Files:** `internal/authz/{capabilities,roles,matrix_test,authz_test}.go`, `docs/04-domain-model.md` §6, §6A, `docs/12-prerequisites-and-launch-gates.md` where it quotes them.
**Interfaces — Produces:** `RoleSwitchesManage = "role_switches.manage"` (Owner), `RestaurantsRoleSwitchesManage = "restaurants.role_switches.manage"` (Platform Owner), `RestaurantsChangeRequestsRecord = "restaurants.change_requests.record"` (Platform Owner, Menuly Admin, Support); `CapabilityInfo.Retired bool`.

Retired in this release (still stored for their roles, on no route, in no table row; removed from code in the next release that is not switched back): `restaurants.content.approve`, `restaurants.translation.approve`, `restaurants.branding.approve`, `restaurants.photos.approve`, `restaurants.own_edit.approve`, `content.external_approval.record`, `translation.approve_menuly`, `photos.source.view`.

- [x] Tests first: `TestRetiredCapabilityHasNoRowAndNoRoute`; `TestRetiredCapabilityStaysStored` (after `SyncSystemRoles` the roles that hold it today still have the row); `TestManagerIsOwnerWithoutRoleSwitches` replaces `TestOwnerAndManagerSame`; `TestSupportOnlyPriceAvailabilityAndRequests`; `TestNobodyInternalConfirmsDietaryInOwnName` (no internal role holds `content.dietary_attributes.set`). The exact Staff set changes only by `photos.source.view`; the Photographer's does not change.
- [x] Rewrite §6.1 and §6.2 to the model of §6A for what is built; the rows of unbuilt parts (tables, bills, sales, plans, PIN) move word for word to a new §6.3 "Rows of tasks not built yet"; delete §6A. The matrix test must reset its section at every `### ` heading, so §6.3 is not read; add `TestMatrixReadsOnlyBuiltSections`.
- [x] The routes that use a retired capability are removed in Tasks 6 to 8, each with its handler; until then `TestRetiredCapabilityHasNoRowAndNoRoute` lists them in `routesRemovedLater`, a list Task 8 deletes.
- [x] Quick checks.

### Task 3: Role switches

**Model:** Sonnet 5.6, `high` (permissions, database rules).
**Files:** `00015_role_switches.sql`, `internal/authz/switches.go`, `migrations/roles.go`, `internal/tenancy/{switches,handlers_switches}.go`, `internal/authz/access.go`, `internal/{identity,tenancy,notify}/queries.sql`, `internal/audit/events.go`, `openapi.yaml` (tag `role-switches`).
**Interfaces — Produces:**

```go
type Switch struct { Key, Role string; DefaultOn, Available bool; Capabilities []Capability }
var Switches []Switch
func (s *Switches) List(ctx context.Context, rid, actor uuid.UUID) ([]SwitchState, error)          // package tenancy
func (s *Switches) Set(ctx context.Context, rid, actor uuid.UUID, key string, from, to bool) error
```

| Key | Role | Start | Capabilities now |
|---|---|---|---|
| `manager.members` | manager | on | `members.manage` |
| `manager.details` | manager | on | `profile.contacts.edit` |
| `staff.prices` | staff | on | `catalog.price.update` |
| `staff.availability` | staff | on | `catalog.availability.update`, `catalog.unavailable_rule.update` |
| `staff.orders`, `staff.bills` | staff | on | none yet (`Available: false`) |
| `staff.sales` | staff | off | none yet (`Available: false`) |

Migration: `restaurant_role_switches` as doc 05 §3.13, with an extra policy `member_read` (SELECT, `app_tenant`, the condition of `restaurants.member_read`); platform tables `role_switches(key, role_id, default_on)` and `role_switch_capabilities(switch_key, capability)`, written only by `SyncSystemRoles`; view `member_capabilities(restaurant_id, user_id, role_id, capability)` `WITH (security_invoker = true)`: the role's capabilities minus those of a switch that is off, a missing row meaning `default_on`.

- [x] Tests first: `TestSwitchOffRefusesNextRequest` (each of the four available switches: 200, Owner turns it off, 403 with the same session, on again 200); `TestSwitchReadInUserScope` (the access query, which runs without a restaurant scope, sees the "off" row); `TestSessionEndpointFollowsSwitch`; `TestSwitchDefaultsWithoutRow`; `TestSwitchNeverAffectsOwner`; `TestUnknownSwitchIs404`; `TestConcurrentSwitchChangeConflicts`; `TestRoleSwitchPermissions` (Manager, Staff, Menuly Admin, Support, Photographer refused; Platform Owner allowed); isolation test.
- [x] Every read of a **member's** capabilities uses the view: `access.go` `restaurantAccess`, identity `ActiveMemberships`, tenancy `queries.sql` lines 32, 270, 281, notify `queries.sql` lines 29 and 49. Reads of internal roles stay. `TestNoMemberCapabilityBypassesSwitches` greps the SQL and Go sources for `restaurant_memberships` joined to `role_capabilities` outside the view.
- [x] Event `restaurant.role_switch_changed` (`switch_key`, `from`, `to`), in the same transaction.
- [x] `make migrate`, `make rlscheck`; quick checks.

### Task 4: Change requests and the gate

**Model:** Sonnet 5.6, `high` (new pattern, concurrency).
**Files:** `00016_team_changes.sql`, `internal/teamchange/`, `sqlc.yaml`, `openapi.yaml` (tag `change-requests`), `audit/events.go`.
**Interfaces — Produces:**

```go
type Kind string // text, price, availability, structure, visibility, settings, translation, languages, dietary
type Actor struct { UserID uuid.UUID; Internal, HoldsDraft bool; Request *uuid.UUID }
type Op struct { Hide, UpdatesRestaurant bool }          // UpdatesRestaurant: take the stronger row lock
type Pass struct { Ended bool; Request *uuid.UUID }   // zero for a restaurant actor
func Gate(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a Actor, op Op, now time.Time) (Pass, error)
type Change struct { Kind Kind; SubjectType string; SubjectID, EventID uuid.UUID; Detail Detail }
type Detail struct { Fields []string; From, To string }
func (p Pass) Tell(ctx context.Context, tx pgx.Tx, rid uuid.UUID, a Actor, c Change, now time.Time) error // no-op for a restaurant actor and before onboarding ended, except Kind dietary
func Ended(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (bool, error)
```

Migration: `review_requests.kind` (`items`, `onboarding`; default `items`) with a partial unique index for one open onboarding request per restaurant; the trigger `translations_reopen_on_cancel` also fires for `kind = 'onboarding'`, so the previous release can cancel such a request without stranding its translations (D-75); `restaurants.onboarding_approved_at timestamptz`, `onboarding_approved_by uuid` (both or none), with `UPDATE` on the two columns for `app_tenant`; a restaurant whose status is not `onboarding` needs no backfill. `change_requests` as doc 05 §3.13; insert and select only; `screenshot_asset_id` without a foreign key until Photos; the service requires the note. `team_changes(id, restaurant_id, change_request_id, event_id NOT NULL, kind, subject_type, subject_id, detail jsonb, made_by, made_at, emailed_at)`: composite key to `change_requests`, insert and select for `app_tenant`, `UPDATE (emailed_at)` for `app_platform` only, index `(restaurant_id, made_at DESC, id)` and a partial index on `emailed_at IS NULL`. `approvals`: `change_request_id`, capacity `menuly_on_request` with channel `in_app_save_and_approve`; a check that the column is set exactly for that capacity; the existing checks are replaced by wider ones that accept every old pair.

`Gate` takes the restaurant row `FOR SHARE`; with `UpdatesRestaurant` (tax display, unavailable default, picked languages) it takes `FOR UPDATE` at once, as `tenancy` does today, so two of them cannot deadlock.

Grants: `app_tenant` and `app_platform` read `team_changes`, `change_requests` and the new tables of 00015 (the view runs with the caller's rights); `app_readonly` reads them through `readonly_read`, as the other tenant tables.

- [x] Tests first: `TestGate`, one named case per row of the rule table; `TestChangeRequestValidation` (`asked_by` 1 to 100 characters **[R]**, plain text; `asked_via` of the four; `asked_at` not in the future; note 1 to 2,000); `TestChangeRequestAppendOnly` (update and delete refused by the database); `TestRequestEventHasNoPersonalData` (`change_request.recorded` holds only `asked_via` and `has_screenshot`); `TestRequestOfOtherRestaurantInvalid`; `TestRequestAfter24HoursInvalid`; permission (Photographer refused, Support allowed) and isolation tests.
- [x] `make migrate`, `make rlscheck`; quick checks.

### Task 5: Every team change goes through the gate

**Model:** Sonnet 5.6, `high` (concurrency, permissions).
**Files:** `internal/catalog/{catalog,items,fastupdate,handlers}.go` and tests; `openapi.yaml` (header parameter `ChangeRequest`, the four 409 codes).
**Interfaces — Consumes:** Task 4. **Produces:** `catalog.Actor` becomes `teamchange.Actor`; `func (s *Service) change(ctx context.Context, rid uuid.UUID, a Actor, op teamchange.Op, fn func(tx pgx.Tx, p teamchange.Pass) error) error`, used by every method that writes.

- [x] `TestEveryAdminMenuRouteIsGated`: walks every unsafe route under `/api/admin/restaurants/{rid}/` and, for each one that is not on an explicit list of exempt routes with a reason each (members, contacts, slug, ownership, switches, change requests, recorded diet confirmations and the like), on a restaurant whose onboarding ended, sends a valid body without the header and expects 409 `change_request_required` and no changed row. A new route without the gate fails it. Routes that Tasks 6 to 8 change or remove stand on the list as "until Task N" and leave it there. Hide a category, hide a dish and default `hide` are saved without the header.
- [x] `TestShowNeedsRequest` (making a hidden dish visible is not exempt); `TestSupportPriceInOnboardingRefused`; `TestSupportPriceWithRequest`; `TestOneRequestCoversSeveralChanges`; `TestRestaurantActorNeverGated`; `TestConcurrentSettingsChanges` (two settings saves at once: one wins, one is 409, no deadlock).
- [x] `TestTeamChangeIsTold`: each change after onboarding writes exactly one `team_changes` row with its audit event's ID; before onboarding ended, none.
- [x] The header is read once, in `actor()`; a header that is not a UUID is 409 `change_request_invalid`.
- [x] Quick checks.

### Task 6: One Save and the diet confirmation

**Model:** Sonnet 5.6, `high` (new pattern).
**Files:** `00017_dietary_confirmation.sql`, `internal/content/{dietary,workflow,drafts,states}.go`, `internal/catalog/{items,handlers}.go`, `openapi.yaml`, `httpserver/server.go`.
**Interfaces — Produces:**

```go
type Confirmation struct { By uuid.UUID; At time.Time; Via string; RecordedBy *uuid.UUID }
func DietaryState(c ItemContent, conf *Confirmation) string            // "none" | "needed" | "confirmed"
func PublicDietary(c ItemContent, conf *Confirmation) ItemContent      // unconfirmed: class, Jain, vegan empty, allergens not_provided
func Carry(prior *ItemContent, conf *Confirmation, next ItemContent) *Confirmation
func ConfirmDietary(ctx context.Context, tx pgx.Tx, rid uuid.UUID, seen []Seen, conf Confirmation, now time.Time) error
func (s *Service) SaveItem(ctx context.Context, rid, iid uuid.UUID, a Actor, in DraftInput) (content.Draft, error) // replaces SaveItemDraft and SaveAndApprove
```

What `SaveItem` and `CreateItem` do: restaurant actor → approved (`restaurant_approver`, `in_app_save_and_approve`); team in onboarding → draft; team after onboarding → approved (`menuly_on_request`, with the request).

Migration: the four columns of doc 05 §3.13 with checks (by, at and via all or none; `recorded_by` set exactly when via is not `app`; never the confirmer). Backfill of approved revisions that have details: a `restaurant_approver` approval in the app confirms, via `app`; an approval with evidence by `phone` or `whatsapp` confirms for the person who agreed, recorded by the employee; every other one stays unconfirmed. Revisions in `internal_review` move to `awaiting_approval`, as the last statement: a deferred trigger on the state blocks a later `ALTER TABLE` in the same transaction. `TestMigrationWithInternalReviewRow` runs it on a filled database.

- [x] Tests first: `TestOwnerSaveApprovesAtOnce` and `TestOwnerNewItemApprovedAtOnce`; `TestStaffCannotSave`; `TestStaleSaveRefused` (409, nothing written); `TestOwnerSaveReplacesWaitingVersion` (old one `discarded`, new one approved, the waiting target set aside); `TestTeamSaveInOnboardingStaysDraft`; `TestTeamEditOfReturnedVersion` (a version waiting in no open request is replaced by a new draft); `TestSaveOldBodyRefused` (`action` or `evidence` in the body is 400).
- [x] `TestConfirmationMatrix`: details set in the Owner's own Save → confirmed; the team's details left as they were, without the tick → needed; with the tick → confirmed; team change of only the offer → carried; team change of the name or the description → needed; the Owner's change of the description of a confirmed dish → confirmed by the Owner; price change → untouched; `TestIngredientChangeNeedsConfirmationAgain`; `TestPublicDietaryHidesUnconfirmed`, with "contains no allergens" also hidden.
- [x] `TestRecordedConfirmation`: the confirmer must be an active Owner or Manager, `confirmed_via` `phone` or `whatsapp`, the time not before the version was made and not in the future; told to the Owner, in onboarding too; a changed hash is 409 `content_changed`; `TestConfirmBatchAllOrNothing`.
- [x] `audit/events.go`: `approval.recorded.approver_capacity` gains `menuly_on_request`, and the event gains `change_request_id` (null otherwise); `checkPairing` accepts the new pair. Event `item.dietary_confirmed` (`revision_id`, `via`, `confirmed_by`, `recorded_by`), never the values.
- [x] Remove the routes and handlers of single-version submit, internal review, return, send, approve, on behalf, request changes and external approval; keep `withdraw`. Quick checks.

### Task 7: The onboarding approval

**Model:** Sonnet 5.6, `high` (concurrency, new pattern).
**Files:** `00018_onboarding_approval.sql`, `internal/content/{onboarding,onboarding_handlers,reviews}.go`, `openapi.yaml` (tag `onboarding-approvals`), `httpserver/server.go`, `internal/notify/onboarding_job.go`.
**Interfaces — Produces:**

```go
func SendOnboarding(ctx context.Context, tx pgx.Tx, rid, by uuid.UUID, assignee *uuid.UUID, now time.Time) (SentMenu, error) // nil: the restaurant's assignee
func CurrentOnboarding(ctx context.Context, tx pgx.Tx, rid uuid.UUID) (*MenuForApproval, error)
func MenuHash(m MenuForApproval) [32]byte
func ApproveOnboarding(ctx context.Context, tx pgx.Tx, rid, id, by uuid.UUID, menu [32]byte, dietary []Seen, now time.Time) error
func RequestOnboardingChanges(ctx context.Context, tx pgx.Tx, rid, id, by uuid.UUID, comments []TargetComment, now time.Time) error
```

Migration: target decision `replaced`; unsent requests cancelled. (`kind` and its index come with 00016.)

Rules: **Send** closes old open requests, then takes the open version of every dish that is not archived and every checked translation in a picked language; it is refused when a dish still has an unanswered comment (409 `changes_open`), when onboarding ended (409 `onboarding_ended`) and when the menu has no dish (409 `menu_empty`); its answer gives `unchecked_translations`. `MenuHash` covers, in menu order, category names and visibility, dish IDs, prices, visibility, availability and the rule for a sold-out dish, the restaurant's unavailable default, tax display, the picked languages, the content hash of each version (waiting or approved) and of each translation. **Approve** locks everything it hashes, in the lock order (restaurant, request, menu, categories, items, translations), then compares the hash (409 `content_changed`), approves English first and then translations (`restaurant_approver`, `in_app_review`), confirms the ticked diet details, completes the request and sets `onboarding_approved_at`, all in one transaction. **Ask for changes** moves the named targets to `changes_requested`; the other versions keep waiting, in no request, and the other translations go back to `checked`. An onboarding request never completes by itself when its last target is set aside.

- [x] Tests first: `TestSendTakesWholeMenu`; `TestAssigneeAndQueue` (default, change, filter); `TestSendRefusals`; `TestSendMoreThan300` (400 dishes in three languages); `TestApproveAfterMenuChangeConflicts` (price, category name, Owner's Save, order: one case each); `TestSaveRacesOnboardingApproval` (two transactions, both orders, polling with a deadline, no sleep); `TestPriceChangeDuringApprove` (a Staff price change that starts after Approve began waits for it); `TestOldRoutesRefuseOnboardingRequest` (`decisions` and the old `cancel` answer 409 `revision_state` and change nothing); `TestPreviousReleaseCancelReopensTranslations` (the old release's statement); `TestApproveEndsOnboarding` (the next team save needs a request); `TestApproveWithoutTicksLeavesDetailsNeeded`; `TestApproveWhenOwnerSavedEverything` (no target left, still approvable); `TestTwoApproversOneWins`; `TestRequestChangesThenResend`; `TestCancelReturnsMenuToTeam`; `TestOldRequestStillDecidable` (and does not end onboarding); permission (Staff and every internal role refused to approve) and isolation tests.
- [x] Measure: approve 300 dishes with 900 translations on the local stack; record the time under Evidence. Above 5 seconds **[R]**, batch the updates before going on.
- [x] `notify/templates.go` picks `<name>.<locale>.txt` and falls back to `<name>.txt` for the five old emails, which change in Four languages; `email.sent.template` in `audit/events.go` gains `menu_approval`, `menu_sent_back` and `team_changes`. Emails `menu_approval` (to the Owner and active Managers) and `menu_sent_back` (to the team members who edited, one per person and decision), each in four languages; events `onboarding.sent`, `onboarding.approved`, `onboarding.changes_requested` with counts only. The sentence in `review_requested.txt` that Menuly publishes the changes is removed.
- [x] Remove the admin routes that build, send and decide item requests. Quick checks.

### Task 8: Languages and translations

**Model:** Sonnet 5.6, `high` (concurrency).
**Files:** `00019_enabled_locales.sql`, `internal/translation/{languages,translations,decisions,handlers}.go`, `queries.sql`, `internal/content/translation_requests.go`, `openapi.yaml`, `httpserver/server.go`.
**Interfaces — Produces:** `func SetEnabled(ctx context.Context, tx pgx.Tx, rid uuid.UUID, from, to []string) error`; `Language` loses `Approver` and gains `Enabled bool`; `func SourceEdited(ctx context.Context, tx pgx.Tx, rid, item uuid.UUID, source [32]byte, now time.Time) error`.

Migration: `restaurants.enabled_locales text[] NOT NULL DEFAULT '{en}'`, always containing `en`, only the four codes, no doubles; backfilled with the languages the restaurant had selected and every language that has an open, approved or outdated translation, so none that could be shown today is switched off; `UPDATE` on the column for `app_tenant`.

- [x] Tests first: `TestEnabledLocales` (English cannot be removed; unknown code 422; stale `from` 409; event `restaurant.languages_changed`); `TestTeamLanguagesNeedRequestAfterOnboarding`; `TestLanguageOffKeepsTranslations`.
- [x] Design note 1 (D-161): `TestTranslateDraftInOnboarding` (the source is the open version, else the approved one); `TestOnlyPickedLanguagesInOnboarding` (save, check and "Still correct" in a language that is not picked are 409 `language_not_picked`; existing drafts of a language that is switched off stay and are not sent); `TestDraftEnglishChangeReturnsTranslationToDraft`; `TestDraftEditNeverOutdatesApproved`; `TestAfterOnboardingOnlyApprovedEnglish`.
- [x] `TestTranslationSaveAfterOnboarding`: with a request, a complete translation is saved, checked and approved in one step and told to the Owner; an incomplete one is 422; without a request 409. `TestStillCorrect`: any holder of `translation.review`, in onboarding directly, later with a request.
- [x] Remove the per-language approver, Menuly's language approval, own approval and translation requests; old rows stay readable in the item's history. Delete `routesRemovedLater` (Task 2) and the last "until Task N" entries (Task 5). `Publishable` gains the filter on `enabled_locales`. Quick checks.

### Task 9: Telling the Owner

**Model:** Sonnet 5.6, `high` (jobs).
**Files:** `internal/teamchange/{notices,handlers}.go`, `internal/notify/team_changes_job.go`, `templates/team_changes.<locale>.txt`, `cmd/menuly` worker registration, `httpserver/server.go`, `openapi.yaml` (tag `notices`).
**Interfaces — Produces:** `type Notifier interface { TeamChanged(ctx context.Context, tx pgx.Tx, rid uuid.UUID, at time.Time) error }` in `teamchange`, implemented in `notify` and injected into `catalog`, `content` and `translation` as `content.Notifier` is today; `Service.change` and its counterparts call it after `Tell`. It enqueues `notify.team_changes_email` with args `{restaurant_id, window}`; `window` is the start of the 10-minute window, the job is unique by its args and runs one minute after the window ends.

- [x] Tests first: `TestNoticesList` (newest first, subject's current name, `asked_by`, `asked_via`, `asked_at` and what changed; hide and recorded diet confirmation without a request; Staff refused; isolation); `TestOneEmailPerWindow`; `TestChangeDuringSendGoesToNextEmail`; `TestEmailRunTwiceSendsOnce`; `TestEmailOnlyToActiveOwner` (after an ownership transfer, the new Owner); `TestEmailHasNoPriceNoNoteNoAsker`; `TestEmailInOwnersLanguage` (`ui_locale`, else English); at most 20 lines, then "and N more".
- [x] `TestNewTemplatesInFourLanguages` (all three new emails).
- [x] Quick checks.

### Task 10: Menu screens with one Save

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/menu-editor/src/`, `packages/i18n/src/*/{save,change_request,dietary}.ts`.

- [x] Tests first (Testing Library, by role and label): `the Owner sees one Save button and no draft or approve button`; `after Save it says the menu is not live yet` (FR-6.3; "live" comes with Publishing); `a stale save keeps the typed text and explains`; `details entered by Menuly show a tick to confirm them`; `an unconfirmed detail reads "Not provided"`.
- [x] Admin: `after onboarding the form is locked until a request is recorded`; `the bar shows who asked and until when the request can be used, and offers a new one`; `Hide works without a request`; `while an approval waits, editing is off and says why`; the quick screen, prices, order and settings use the same bar. The request form: who asked, how, when (India time), call note.
- [x] Delete what is left of `RevisionActions` for states that no longer exist. axe at 360 px and desktop; quick checks.

### Task 11: Approval screens

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/approvals/src/MenuApproval.tsx`, `apps/restaurant-dashboard/src/ApprovalRoute.tsx`, `apps/admin-dashboard/src/restaurants/SendMenu.tsx`, `reviews/`, `packages/i18n/src/*/menu_approval.ts`.

- [x] Tests first: `the whole menu is shown by category with prices and translations`; `diet and allergen details are listed apart, each with a tick`; `Approve says how many details stay unconfirmed and lets the person go on`; `a comment on one dish sends the menu back`; `a changed menu reloads and says so`; `Correct it yourself opens the dish`; admin: `Send says how many translations are unchecked`, `Cancel the request`, `the person in charge can be changed`, `the queue shows the request`, `before onboarding ends the translation sheet offers only the picked languages and links to picking them`; `after onboarding the translation sheet uses the request bar of the menu screens`.
- [x] Remove the send dialog of translations and `ExternalApproval` with its use in `ReviewScreen`; `ReviewScreen` stays for old requests. The page with 300 dishes stays usable at 360 px. axe (runs with the journeys, Task 14: not run yet); quick checks.

### Task 12: Switches, languages, notices and the home page

**Model:** Sonnet 5.6, `medium`.
**Files:** `packages/dashboard-shell/src/RoleSwitches.tsx`, `packages/approvals/src/LanguagesScreen.tsx`, the restaurant routes and `RestaurantHome.tsx`, admin `Detail.tsx`, `packages/i18n/src/*/{role_switches,languages,notices}.ts`.

- [x] Tests first: `each switch names what it allows and is changed with one press`; `a failed change returns the switch to its old position`; `orders, bills and sales say they take effect later`; `Managers see no link to the switches`; `languages are ticked, English is always on`; `changes by Menuly show what, who asked and when`; `home shows a waiting approval and the number of unconfirmed details`; `diet details can be confirmed one by one or together`; admin: `only the Platform Owner sees the switches`, `a confirmation given by phone or WhatsApp can be recorded`.
- [x] axe at 360 px and desktop (runs with the journeys, Task 14: not run yet); quick checks.

### Task 13: The UPI test page

**Model:** Sonnet 5.6, `medium`.
**Files:** `static/site/upi-test/{index.html,upi.js,qrcode.js}`, `e2e/unit/upi.test.ts` (outside `static/site`, which is published whole; `e2e` gets a Vitest `test` script, so `pnpm test` runs it), `dev/Caddyfile` (site `menuly.localhost:8443`), `infra/scripts/check.sh` only if it lists the package's files.

The release script already copies `static/site` into the package, so no workflow changes. `qrcode.js` is a vendored copy of `qrcode-generator` (MIT) with version, licence and source in its header. The page carries `noindex` and a strict content policy (`default-src 'none'`, own script and style only), so it cannot send anything.

- [x] Tests first: `buildUpiLink({ id: "name@bank", name: "Test Café", amount: "1" })` gives `upi://pay?pa=name%40bank&pn=Test%20Caf%C3%A9&am=1.00&cu=INR&tn=Menuly%20test`; an ID without `@`, with a space or with a second `@` is refused; amount above ₹0 and at most ₹100 **[R]**, two decimals; the QR code and the copy field hold exactly the button's link; the UPI ID starts empty; `the page says it is a test page and that a payment made with it is real`, in the four languages; no request leaves the page.
- [x] `/upi-test` and `/upi-test/` both open locally; `make infra-check`; quick checks.

### Task 14: Journeys and documents

**Model:** Sonnet 5.6, `medium`.
**Files:** `e2e/journeys/`, docs 02, 03 §7, 04 §5 and §7, 05 §3, 09 §4, 12; `cmd/menuly/seed.go`.

- [x] Journeys, each with axe at 360 px: `one-save` (Owner changes a dish and presses Save; the Manager sees it); `onboarding-approval` (the team sends, the Owner opens the emailed link signed out, asks for a change, the team sends again, the Owner ticks details and approves; the team is refused without a request, saves with one, and the Owner reads the notice and the email); `role-switches` (the Owner turns prices off, Staff loses it); `translations` rewritten to one approval. The journeys for on-behalf and external approval go with their feature; their other checks move to the new ones.
- [x] The `onboarding-approval` journey also covers what the two removed item-request journeys checked: the emailed link survives signing in, one email each to the Owner and the Manager and none to Staff, and the admin queue shows the request.
- [x] Documents describe what is built: remove "the code today" passages, §3.13 rows that are now real move to their sections, `team_changes` and the view are added, doc 09 lists the new events and marks the retired ones as "old rows only". Doc 06: what Publishing (the end of onboarding, `enabled_locales`, `PublicDietary`), Photos (the screenshot's foreign key and upload) and Four languages (retired capabilities, old email templates) take over.
- [x] Quick checks.

### Build-phase end checks

`scripts/quiet.sh make check`; `make migrate` and `make rlscheck` on a fresh database and on one filled by the release of `main`; that release's binary starts and serves on the migrated database (D-75); `scripts/quiet.sh make e2e`; the screens seen at 360 px, tablet and desktop in English and Kannada.

## Exit check

- The Owner changes a dish and presses Save; no step by Menuly.
- The team's menu is approved as a whole by an Owner or Manager; before that, nothing the team wrote counts as approved.
- After that, every team change without proof is refused, prices and availability included; with proof it is saved and the Owner is told in the dashboard and by email.
- Unconfirmed diet and allergen details read as "not provided".
- Each switch, on and off, is enforced by the server and audited; only the Owner and the Platform Owner change them.
- Old approvals stay readable; the previous release still runs on the new database.
- The founder has tried the UPI page on each phone and noted the result (doc 06 §1.2).

## Evidence

- Plan phase: no code, no tests run. The spec review (2026-12-23) reported 2 high, 9 medium and 8 low findings; all are worked into the plan. Not checked by running: migrations, lock behaviour and the unique email job; their tests are in Tasks 4 to 9.
- Round A: `make check`, `make go-test` with the local database (PostgreSQL 16; production and CI use 17), `make go-lint`, `make sqlc-check`, `make migrate` on an empty database and `make rlscheck` passed. Playwright journeys: not run (no screen changed).
- Calls made while building round A: `hi/` and `ta/` text folders appear with the first area that has all four languages; a hide by the team passes the gate while an approval waits, as the "Any" row of the rule says; a change request's 24 hours run from when it was recorded; `asked_at` may be at most one minute ahead of the server.
- Calls made while building Task 5: a draft save returns its audit event (`content.Draft.EventID`), so the notice can name it; a reorder of dishes is one notice, on the category, with the first moved dish's event; a price notice keeps the old and new amounts in paise, without labels; a hide is recorded without a request even when one is named; `withdraw` and the old requests' `cancel` change nothing approved and need no request, and Task 7 refuses `withdraw` of a version that waits in an onboarding approval; `TestStaffUpdatesPricesAndAvailability` now runs after onboarding, since Support may not change prices before it.
- Calls made while building Task 6: `replaced` joins the review targets' decisions in migration 00017, because a Save that replaces a waiting version needs it; a restaurant's Save with unchanged content and no open version writes no new version, and a tick then confirms it; confirmation by a Save needs the dietary capability; an in-app approval in an old review request confirms the details; a recorded confirmation's time may be one minute ahead and counts from the start of the minute the version was made; an approval recorded from outside by phone or WhatsApp counts in the backfill. The screens changed only as far as the removed routes forced: one Save button and withdraw, no locked view, no evidence, submit or review controls, and the restaurant's editing needs `content.approve`. The diet tick, the kept text after a stale save and the request bar are Task 10's: until then the team's form says nothing useful when a change request is missing. The journey for on-behalf and external approval is removed with its feature.
- Calls made while building Task 7: migration `00019` (picked languages) is built here, not in Task 8, because the approval needs them; sending the menu back also returns the people to email; a whole menu records `onboarding.sent` and not the older `review_request.created` and `sent`, whose counts stop at 300; the restaurant's old request reads hide an onboarding approval, the team's show it; the admin request builder, draft editing and on-behalf decisions went with their routes (part of Task 11's removal), with their component tests and the two item-request browser journeys; until Task 11 no dashboard can send or approve a menu; `CreateReview` and `SendReview` now only make requests of the previous release in tests and go with that machinery; the menu read makes one more query, for the onboarding state; the old review email no longer says who publishes.
- Task 7: `make go-test` (with race detection, local PostgreSQL 16), `make go-lint`, `make sqlc-check`, `make secrets-scan` and `pnpm check` passed. Playwright journeys: not run. Approving 300 dishes with 900 translations on the local stack took 3.8 to 4.2 seconds in three runs (under 5, so no batching); 400 dishes with 1,200 translations took 6.3 seconds; the server's write limit is 30 seconds.
- Calls made while building Task 8: `SetEnabled` also returns the event, for the Owner's notice; "Check" after onboarding also approves and needs a request, so a draft left from before is not stuck; "Still correct" in onboarding leaves the approved row approved and marks it outdated only after onboarding; discard needs no request, since it changes nothing the menu shows; a changed English draft returns only checked translations to draft (waiting ones belong to old requests); a price label's translation change is told as subject `translation`; old translation requests stay decidable, and the on-behalf service code without a route stays with its tests until the old request machinery goes; the languages screen shows progress only until Task 12 adds picking, so until then a language is picked through the API; the translation sheet says when a language is not picked, and sends no request header until Task 11; the translation journeys were rewritten to what exists (team translates and checks in onboarding, new English asks again); the tests of the removed features went with them.
- Task 8: `make go-test`, `make go-lint`, `make sqlc-check`, `make secrets-scan` and `pnpm check` passed. Playwright journeys: not run (they type-check).
- Calls made while building Task 9: the notifier travels on the actor (`teamchange.Actor.Notify`), set in one place in `catalog` and one in `translation`, and `content` gets none because it tells nothing; one email job is asked for per transaction; the job holds the changes locked while it sends, so two runs cannot both send them; with no active Owner the changes stay unsent and go in a later email; the email names each dish, category or price label once per kind of change and links the restaurant's home until the notices screen exists (Task 12); the cursor helpers moved to `httpx`.
- Task 9: `make go-test`, `make go-lint`, `make sqlc-check`, `make secrets-scan` and `pnpm check` passed. Playwright journeys: not run (no screen changed). The Kannada, Hindi and Tamil email texts are not yet checked by a native speaker.
- Calls made while building Task 11: the send dialog of translations and `ExternalApproval` were already gone; the approval page is `/r/:rid/menu/approve`, the path the email links to; a comment box opens per dish or translation; the queue links an onboarding approval to the restaurant page.
- Task 11: `pnpm typecheck`, `pnpm lint`, `pnpm test` and knip passed. axe and the 300-dish page at 360 px: not run.
- Calls made while building Task 12: the home page shows the three latest changes; the notices list is the restaurant app's own; languages are picked on the languages screen, for the team with the change request bar; the diet confirmation list is shared by both dashboards and lives in `menu-editor`.
- Task 12: `pnpm check` passed (round D). axe and Playwright journeys: not run; the journeys are type-checked only.
- Task 13: the unit tests, `pnpm format:check`, `lint`, `typecheck`, knip, `make infra-check` and `make secrets-scan` passed; `/upi-test` and `/upi-test/` open behind local Caddy, with no axe finding, sideways scroll, console message or request at 360 px (English, Tamil) and 1280 px. Not tried on a real phone. Calls made: the page has a language choice with English first; an empty name is left out of the link; `knip.jsonc` ignores the vendored encoder.
- Task 14: `make e2e` passed, 46 of 46 (Chromium, 1280 px and 360 px; Firefox and WebKit are not installed here). Calls made: the journey reset learned the new tables and columns; the menu-entry journey starts in onboarding; the translations journey ends with the one approval; the email of the team's changes is made due at once by the journey; `seed.go` needed no change.
- End checks: `make check` passed; `make migrate` and `make rlscheck` passed on an empty database and on one filled by the release of `main`; that release starts on the migrated database, and its Owner and Staff sign in and read the menu; `make e2e` 46 of 46. New screens seen at 360, 768 and 1280 px in English and Kannada with no axe finding or sideways scroll; the approval page with 303 dishes shows in under a second on this machine. PostgreSQL 16 here; production and CI use 17.
- Task 10: its tests are in `packages/menu-editor/src/save.test.tsx`; they passed with round D.
- Review (2026-12-23), each fix with a test (seen failing first for "Confirm all", the lock, the home page and the notices' values; for the others test and fix were written together): a stale Save with no open version replaced a newer one and could confirm diet details nobody saw, so a Save now names the approved version its form was opened on (`approved_id`); "Confirm all" failed above 117 dishes; the home page marked the approval as viewed; the Owner's notices showed codes and paise and not what was done or how it was asked; the restaurant row's lock could deadlock with an insert that refers to it (`FOR NO KEY UPDATE`); the approval page left out offers, hidden and sold-out dishes and the menu settings; a recorded diet confirmation could be dated before the version was sent, or replace the Owner's own. Documents 03, 04, 05, 06, 09 and the contract's descriptions were brought in line.
- Checks after the review fixes: `make migrate`, `make rlscheck`, `make infra-check`, `make security-check` and `make check` (with the local PostgreSQL 16) passed; `make e2e` 46 of 46 (Chromium only). The changed approval and notices pages, with example answers for offers, hidden and sold-out dishes, were seen at 360, 768 and 1280 px in English and Kannada: no axe finding, no sideways scroll.
