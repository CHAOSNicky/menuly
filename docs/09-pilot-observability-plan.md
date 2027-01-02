# 09 — Pilot Observability & Data Collection Plan (Thin End-to-End Release)

**Status:** the approach is accepted by the founder (D-70); the implementation checklist F (§13) is not complete. Decision status: [`07-decision-register.md`](07-decision-register.md) (authoritative).
**Applies to:** the thin pilot release defined in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) §1.
**Scope guard:** no product features are added. Everything here is either instrumentation inside workflows that already exist in the thin release, AWS configuration, internal scripts and jobs, or team process (Google Sheets, GitHub Issues).
**Legal note:** Section 9 summarises Indian requirements. It is not legal advice. There is no counsel review for the 5–10 restaurant pilot (D-96); counsel confirms it before Menuly scales. The laws apply regardless of size.
**Built and planned:** §4.4 to §4.7 and §4.9 describe the events the code records; in §4.7 the price digest, photo block, probe and reconciliation events arrive with their tasks. A row or value marked "old rows only" is no longer recorded; its stored rows stay readable. The events of §4.8 and §4.10 arrive with their tasks.

---

## 1. Principles

1. **Collect as much as possible about the system and about business users' work.** This covers every state change, failure, latency and team action.
2. **Collect as little as possible about anonymous customers.** This follows confirmed guardrail #11 ("do not over-collect customer analytics data") and the DPDP Act's restrictions on tracking children, whose age we cannot know. The thin release stores **no persistent identifier** for menu visitors. A customer who joins for coupons gives a phone number by choice (D-178); it is never used for analytics, and reports hold only counts.
3. **One authoritative source per measurement.** Every metric in doc 08 maps to exactly one primary source. Other sources are cross-checks only.
4. **Record facts at the moment they happen, on the server.** Domain events are written in the same database transaction as the change they describe. Client clocks are never authoritative.
5. **Never lose the raw record within the retention period.** Aggregates can always be recomputed from raw records, so reports are reproducible.
6. **Pseudonymise outside the database.** GitHub Issues and Google Sheets use pilot codes (`R01`…`R10`) rather than restaurant or person names. One access-restricted roster maps codes to identities.

## 2. Must-have before the first restaurant goes live vs useful later

| # | Must-have before go-live | Section |
|---|---|---|
| M1 | Domain event envelope and thin-release event catalogue, written transactionally to `audit_logs` | 4, 5 |
| M2 | `restaurants.kind` flag (`pilot`, `test`, `demo`, `internal`) so test data never enters pilot metrics | 4.3 |
| M3 | Structured JSON logs with request, restaurant, user and release identifiers; no secrets; 180-day retention (14 days in journald on the instance, 180 days as daily archives in S3, D-95) | 5.2 |
| M4 | Alerts by email through SNS: the uptime alarm, two EC2 status alarms, the on-instance check (`menuly-watch`: disk, memory, failed services, backup age, certificates, API 5xx rate, application alerts) and AWS Budgets; no custom metrics beyond the uptime metric and no dashboard (D-95) | 6.1, 7 |
| M5 | Uptime check outside the application (scheduled Lambda every 5 min, all pilot restaurants; D-92), hourly propagation probe, daily reconciliation job | 5.5 |
| M6 | Caddy access logs (in the journal, archived daily to S3 in `ap-south-1`); nightly roll-up into Postgres; `/q/{code}` served uncached so the API logs every QR redirect | 5.4 |
| M7 | Error tracking for API, worker and dashboards: application logs only; no Sentry in the pilot (D-26) | 7.1 |
| M8 | CloudTrail enabled; PostgreSQL connection and DDL logging to the journal; a break-glass procedure for direct database access | 7.4 |
| M9 | Google Sheets workbook on the company Workspace account (plan per D-48) with roster, time log, support log, QR placements, field tests, usability sessions, interviews; data validation | 5.6 |
| M10 | GitHub labels and issue templates (bug, incident, engineer intervention, pilot feedback) | 5.7 |
| M11 | Weekly report pack (SQL views + scheduled CSV export) and the scorecard sheet | 6 |
| M12 | Lighthouse results persisted beyond CI artifact expiry | 5.3 |
| M13 | Backups (hourly `pg_dump` to S3, daily EBS snapshots, a dump before every migration, monthly long-term copy), S3 versioning and one restore drill | 8 |
| M14 | Privacy baseline: data inventory, notices, consent for usability sessions, team notice for the time log, access control, incident and breach procedure | 9 |
| M15 | Data-quality checks: event registry tests, completeness checks, exclusion rules | 11 |

| # | Useful later (not before go-live) | Trigger |
|---|---|---|
| L1 | Customer-side events (dish, category, language views; unique visitors) and real-user performance (Web Vitals) | **Not collected in the first pilot (confirmed, D-23).** Later Phase 1 only, after legal review; unique visitors via device-local first-visit flags (D-23) |
| L2 | Per-message email delivery tracking (SES event destination) | If invitation or reset problems appear |
| L3 | Automated import of the weekly CSVs into Google Sheets (Sheets API) | If the manual import becomes a burden |
| L4 | Athena tables over the archived access logs for ad-hoc queries | First ad-hoc question the roll-up cannot answer |
| L5 | Distributed tracing (OpenTelemetry / X-Ray) | When latency causes cannot be found from logs |
| L6 | Cross-region backup copies to AWS Hyderabad (`ap-south-2`), which keeps data in India | Before scaling beyond the pilot |
| L7 | S3 Object Lock on the audit/log archive | Before scaling, or if counsel requires tamper-evidence |
| L9 | Alert routing to chat or a paging service | When on-call is formalised (until then: alarm emails with high-priority push on the founder's phone, D-47, §7.2) |
| L10 | Self-service data export for restaurants | Post-pilot product decision |

## 3. Event classes

| Class | What | Where written | Guarantee |
|---|---|---|---|
| **A — Domain events** | Committed business state changes (created, updated, approved, published) | `audit_logs` table, same DB transaction as the change | Exactly one event per committed change. No event if the change rolls back |
| **B — Operational events** | Things that did not change state or happened outside a transaction: failed logins, edit conflicts, failed publications, probes, job failures, requests | Structured logs in journald (archived to S3); selected ones also persisted to ops tables; alert-worthy ones carry an `alert` field that `menuly-watch` emails (§7.2) | At-least-once; complete within log retention |
| **C — Public traffic** | Every public HTTP request seen by Caddy | Caddy access log (journald, archived daily to S3), then a nightly roll-up into Postgres | Complete while the instance is up; requests during an outage are not seen (the uptime check records the outage) |
| **D — Manual records** | Work and observations that happen offline: team time, support contacts, QR placements, in-venue tests, usability sessions, interviews | Google Sheets | As complete as the process discipline (checked weekly, §11) |
| **E — Issues and incidents** | Bugs, incidents, engineer interventions, feedback | GitHub Issues | Permanent history |

## 4. Event specification

### 4.1 Naming convention

`<entity>.<past_tense_action>` in lowercase snake case, for example `item.prices_updated` or `publication.failed`. Names are registered in one Go file (`internal/audit/registry.go`). An unregistered name fails tests (§11). This catalogue supersedes the initial list in `04-domain-model.md` §8.

### 4.2 Common envelope (every Class A event)

| Field | Type | Required | Notes |
|---|---|---|---|
| `event_id` | uuid (v7) | yes | Generated once by the application; unique; used for deduplication |
| `event_name` | text | yes | Registered name |
| `event_version` | int | yes | Bumped when the payload shape changes |
| `occurred_at` | timestamptz | yes | Database clock (`clock_timestamp()`), stored in UTC |
| `restaurant_id` | uuid | yes, except platform events | Platform events (no tenant) are explicitly marked `platform` in the registry |
| `actor_kind` | text | yes | `internal`, `restaurant`, `system`, `customer` (a diner; no user ID and no detail of the person) |
| `actor_user_id` | uuid | if a user acted | |
| `actor_role` | text | if a user acted | Role **at the time of the action** (`owner`, `manager`, `staff`, `platform_owner`, `menuly_admin`, `photographer`, `support`; D-41, D-41a) |
| `source_app` | text | yes | `admin`, `restaurant`, `public`, `worker`, `cli` |
| `device_class` | text | if a user acted | `mobile`, `tablet`, `desktop` (derived from user agent; the raw user agent is not stored) |
| `request_id` | text | if from a request | Joins the event to its log lines |
| `correlation_id` | uuid | optional | Groups related events (a review request, a publication run, an import) |
| `target_type`, `target_id` | text, uuid | yes for entity events | |
| `channel` | text | for approvals | `in_app_save_and_approve`, `in_app_review`, `external_recorded`, `internal_on_behalf` |
| `app_version` | text | yes | Git SHA of the running release |
| `payload` | jsonb | yes (may be `{}`) | Event-specific fields below; validated against the registered schema |

All payload money values are in paise. All durations are in milliseconds (`_ms`) or seconds (`_s`), as the field name states.

### 4.3 Pilot data hygiene fields (in existing tables)

- `restaurants.kind` ∈ `pilot`, `test`, `demo`, `internal`. Default `test`. Set at creation and changed later only by the Platform Owner and Menuly Admin (capability `restaurants.create`, D-105); each change emits `restaurant.kind_changed`. Every report filters on `kind = 'pilot'`.
- Internal users are always `actor_kind = internal`, so team actions never count as restaurant self-service.

### 4.4 Onboarding and access (thin release)

| Event | Class | Key payload fields | Feeds (doc 08) |
|---|---|---|---|
| `restaurant.created` | A | `slug`, `kind` | ON-3 start |
| `restaurant.kind_changed` | A | `from`, `to` | hygiene |
| `restaurant.status_changed` | A | `from`, `to`, `reason` | lifecycle |
| `restaurant.slug_changed` | A | `from`, `to` | QR-3 |
| `restaurant.assignee_changed` | A | `from`, `to` (user IDs, or null for none; D-40) | account ownership |
| `profile.updated` | A | `fields_changed[]` (field names only, never a value) | onboarding progress |
| `branding_revision.created` / `branding_revision.state_changed` | A | `revision_no`, `from`, `to`, `fields_changed[]` | governed branding (D-10) |
| `user.invited` | A (a restaurant event for a restaurant user, a platform event for an internal user; the call sites state which and refuse a mismatch) | `invited_role`, `expires_at`, `invitation_id` | ON-1 |
| `user.invite_suppressed` | B | `reason` (`invite_suppressed`: the invited email belongs to an internal or a disabled user; the invitation was answered as a success and nothing was written), `email_hash` | |
| `user.invitation_accepted` | A (scoped like `user.invited`) | `invitation_id`, `seconds_since_invite` | ON-1, RV-2 |
| `user.internal_roles_changed` | A (platform) | `from`, `to` (role keys) | permissions |
| `user.disabled` | A (platform) | — (every session of the user is revoked) | security |
| `user.invitation_expired` | A (system; a restaurant event for each restaurant of the invited memberships, a platform event for an internal user's invitation) | `invitation_id`; recorded once per token by the daily job `identity.expire_invitations` | ON-1 friction |
| `membership.role_changed` | A | `from`, `to` | permissions |
| `restaurant.role_switch_changed` | A | `switch_key`, `from`, `to` | permissions |
| `membership.removed` | A | `membership_id` | OP-1 |
| `membership.ownership_transferred` | A (by a Platform Owner or Menuly Admin, D-41, D-101) | `from_user_id`, `to_user_id`, `evidence` (how the restaurant agreed, at most 2000 characters; the former Owner becomes a Manager) | permissions |
| `email.sent` | A (system, platform) | `template` (`invitation`, `password_reset`, `review_requested` (old rows only), `changes_requested`, `translation_changes_requested`, `menu_approval`, `menu_sent_back`, `team_changes`, `owner_notice`), `provider_message_id` (the SMTP Message-ID or the SES message ID) | ON-2 |
| `auth.login_succeeded` | A (platform when internal; for a restaurant user one tenant event per restaurant with an active membership, platform when it has none) | `app`, `session_id_hash` | engagement |
| `auth.login_failed` | B (with `client_ip`) | `reason` (`bad_password`, `unknown_user`, `throttled`, `disabled`, `wrong_app`, `access_closed`), `email_hash` | security, ON-1 friction |
| `auth.password_reset_requested` | A for an active user of the dashboard (scoped like `auth.login_succeeded`); otherwise B (with `client_ip`) | `email_hash`; on B also `reason` (`unknown_user`, `wrong_app`, `disabled`, `invited`, `reset_limited`: the account had 3 reset emails in the last hour, D-102, and the line also carries `user_id`) | ON-2 |
| `auth.password_reset_completed` | A (scoped like `auth.login_succeeded`) | — (every session of the user is revoked) | ON-2 |
| `auth.session_revoked` | A (scoped like `auth.login_succeeded`) | `reason` (`logout`, `user_disabled`, `totp_reset`); recorded only when at least one session was revoked | OP-1, BG-2 drill 8 |
| `auth.password_changed` | A (scoped like `auth.login_succeeded`) | — (every other session of the user is revoked) | security |
| `internal.restaurant_accessed` | A (a restaurant event, actor kind `internal`) | `reason` (optional, at most 500 characters; the access middleware sets none). Recorded on an internal user's first granted request for a restaurant in a session, once per session and restaurant (an in-process set; a restart may record it again). A request whose event cannot be written fails | audit of team access |
| `auth.totp_enrolled` | A (scoped like `auth.login_succeeded`) | `user_kind` (`internal`, `restaurant`), `role` (the internal user's first role, or the membership's role of each tenant event; null without an active membership); every other session of the user is revoked | D-09 coverage; restaurant-user adoption of optional TOTP (D-36) |
| `auth.totp_failed` | B (with `client_ip`) | `user_id`, `reason` (`bad_code`, `bad_recovery_code`, `throttled`); counts towards the account limit of D-100 | security |
| `auth.recovery_code_used` | A (platform) | `remaining_codes` | security |
| `auth.totp_reset` | A (platform, also for a restaurant user: it is a Menuly-team action) | `reset_by` (a user ID, or `break_glass`), `verification_method` (`video_call`, `in_person`, `phone_known_number`; `break_glass` for the command); the factor and recovery codes are removed and every session of the user is revoked | recovery procedure audit |
| `auth.break_glass_used` | A (platform) + GitHub issue; the target is the user whose factor is reset | `operator` (the issue label `issue-<n>`, never a name), `reason` (at most 500 characters) | D-50 |

Offline onboarding milestones (first contact, menu source received, missing info received, QR printed, QR installed) go in the roster sheet with dates, because they do not happen in the system.

### 4.5 Menu creation and updates

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `category.created` / `category.updated` / `category.archived` | A | `fields_changed[]` (`name`, `visibility`; empty for `archived`) | ME-3 |
| `category.restored` | A | `fields_changed[]` (empty): an archived category came back with an earlier version (D-197) | PB-8 |
| `category.reordered` | A | `moved_count` | |
| `item.created` | A | `category_id`, `price_mode`, `created_via` (`manual`, `import`) | ME-3 |
| `item.prices_updated` | A | `before` and `after` lists of `{label, amount_paise}`, `price_mode` before/after, `in_published_baseline` (bool) | UP-3, UP-4, PB-6 |
| `item.availability_updated` | A | `from`, `to`, `unavailable_display` (the item's own rule, null for the restaurant's default), `in_published_baseline`; a change of the display rule records it with `from` equal to `to` | UP-3, UP-4, PB-6 |
| `item.structure_updated` | A | `changes` (category, order, visibility; per D-44) | ME-3 |
| `restaurant.tax_display_changed` | A | `from`, `to` | D-14 |
| `restaurant.unavailable_default_changed` | A | `from`, `to` (`hide`, `show_as_unavailable`) | |
| `restaurant.search_indexing_changed` | A | `from`, `to` (`on`, `off`) | D-34 |
| `item.archived` | A | — | |
| `item.restored` | A | — (an archived item came back with an earlier version, D-197) | PB-8 |
| `revision.created` | A | `revision_no`, `based_on_revision_id`, `fields_present[]`, `provenance` (the dish details `cook_minutes`, `spice_level`, `serves_min`, `serves_max`, `calories_kcal`, `highlight` and `pairs_with` are fields too) | ME-4, ME-5 |
| `revision.saved` | A | `save_seq`, `fields_changed[]` (explicit saves only, no autosave noise; the offer fields `offers`, `offer_valid_from`, `offer_valid_to` and the dish details are fields too) | ME-6 friction |
| `revision.state_changed` | A | `from`, `to`, `comment_present` (every move: send, approve, supersede, request changes, withdraw; in old rows also submit, internal review and return; never the comment) | RV-3 |
| `revision.allergen_state_set` | A | `state` (`contains`, `none_confirmed`, `not_provided`), `codes_count` | RV-1, D-16 |
| `edit.conflict_detected` | B | `target_type`, `target_id`, `expected_version`, `actual_version` | ME-1, UP-2 |
| `edit.validation_failed` | B | `target_type`, `field_errors[]` (field names and codes only, never the values) | ME-6 |

### 4.6 Owner or Manager review and approval

A translation's approval is recorded with `approval.recorded` too, with `target_type` `item_translation` or `text_translation`; a photo's with `photo_version`, when an Owner or Manager saves it, the team saves it on the restaurant's request, or the onboarding approval approves it.

Old rows only: `menuly_language_approver`; an approval given by the Platform Owner or Menuly Admin on the restaurant's behalf (D-101) is recorded with `approval.recorded`: the internal approver is `approver_user_id` and the evidence (method, who agreed, when, note) is mandatory (D-108); a Platform Owner's own edit (D-109) is recorded with `approver_capacity` `platform_owner_own_edit` and carries evidence only for dietary or allergen data. `evidence_asset_id` is null: a screenshot belongs to a change request and is reached through `change_request_id`. The note is never in the event.

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `change_request.recorded` | A | `asked_via` (`phone`, `whatsapp`, `email`, `in_person`), `has_screenshot`; never who asked, the note, the screenshot's ID or a link to it | changes on request |
| `onboarding.sent` | A | `revision_count`, `translation_count`, `unchecked_translation_count` (open translations in a picked language that were left out), `photo_count` | RV-3 start |
| `onboarding.approved` | A | `revision_count`, `translation_count`, `dietary_confirmed_count`, `seconds_since_sent`, `photo_count` | RV-1, RV-3 |
| `onboarding.changes_requested` | A | `revision_count`, `translation_count`, `photo_count` (those sent back), `seconds_since_sent`; never the comments | RV-3, ME-4 |
| `review_request.created` (old rows only) | A | `target_count`, `target_types{}` | RV-3 |
| `review_request.sent` (old rows only) | A | `target_count`, `notify_channel` (`email`) | RV-3 start |
| `review_request.viewed` | A | `first_view` (bool; recorded on the first open by a restaurant user only, so always true), `seconds_since_sent` | RV-3 breakdown (sent → seen → decided) |
| `review_request.assignee_changed` | A | `from`, `to` (user IDs, null for none) | D-40 |
| `review.changes_requested` | A | `review_request_id`, `target_type` (`item_revision`, `photo_version`, `item_translation`, `text_translation`), `target_id`, `seconds_since_sent` (`review_request_id` and `seconds_since_sent` are null outside a review request; a batch decision of a request records one per target), `on_behalf`, `evidence_method` and `agreed_by_user_id` (null unless decided on the restaurant's behalf) | RV-3, ME-4, PH-6 |
| `approval.recorded` | A | `target_type`, `target_id`, `target_content_sha256`, `approver_user_id`, `approver_capacity`, `channel` (`in_app_save_and_approve`, `in_app_review`; old rows only: `external_recorded`, `internal_on_behalf`), `approved_at`, `recorded_by_user_id`, `evidence_asset_id`, `approval_id`, `evidence_method`, `agreed_by_user_id` (null without evidence), `review_request_id`, `seconds_since_sent` (null outside a review request), `change_request_id` (the restaurant's recorded request of a `menuly_on_request` approval, otherwise null) | RV-1, RV-3, RV-5, RV-8 |
| `item.dietary_confirmed` | A | `revision_id`, `via` (`app`, `phone`, `whatsapp`), `confirmed_by`, `recorded_by` (the team member who wrote it down, null in the app); never the details | RV-1, ME-4 |
| `review_request.closed` | A | `state` (`completed`, `partially_completed`, or `cancelled` when the team cancels a draft or sent request), `approved_count`, `changes_requested_count`, `pending_count`, `archived_count` (targets set aside: the subject was archived, or its English changed), `duration_s` (from the send; null for a request cancelled before it was sent) | RV-3, RV-4 |

Reminders to the Owner or a Manager sent over WhatsApp or phone are logged in the time log as `review_chasing` (RV-6).

### 4.7 Publishing and correctness

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `publication.preview_generated` | A | `diff_counts`, as in `publication.activated`: the preview of a first publication, or of an earlier version (against the newest one), was read | RV-8 |
| `publication.activated` | A | `version_no`, `kind` (`first`, `save`, `restore`), `published_by`, `restored_from`, `change_request_id`, `items_in_baseline`, `diff_counts` (dishes and categories added, changed and removed, photos changed, whether branding or translations changed) | RV-8, PB-8 |
| `public_snapshot.rendered` | A | `version_no`, `trigger` (`publish`, `change`, `restore`, `scheduled`), `snapshot_sha256`, `snapshot_bytes`, `public_item_count`, `build_ms`, `lag_ms` (the change that asked → live; null without one), `source_event_id` (that change, whose row names the person) | PB-6, PB-7, PB-8, PB-9 |
| `public_snapshot.skipped_no_change` | A | `snapshot_sha256`, `source_event_id` | noise check |
| `publication.failed` | B + persisted | `version_no` (null when none was read), `stage` (`build`, `validate`, `copy_images`, `write`), `error_code`, `attempt`; the log line adds `restaurant_id` | PB-4, PB-7 |
| `media.renditions_released` | A | `count`: the public files made for a picture | PH-2 |
| `media.renditions_removed` | A (system) | `count`: the public files removed because no live menu used them for 24 hours | storage |
| `menu.paused` / `menu.resumed` | A | `by` (`menuly`, `trial`, `subscription`): which pause began or ended; the menu is live again only when none is left. `menu.paused` by `menuly` also has the internal `reason` | OP-1, D-04, D-198 |
| `trial.reminder_sent` | A (system) | `days_before_end` (7, 3, 1: which reminder), `channel` (`email`); recorded when the email is sent | D-04, D-199 |
| `trial.expired` | A (system) | `trial_ends_at`, `recovery_ends_at`; recorded when the pause takes effect, followed by `menu.paused` (automatic, D-04) | D-04 |
| `trial.recovery_period_ended` | A (system) | `recovery_ends_at`, `subscription_state`, `sessions_revoked`; restaurant dashboard access closed (D-04) | D-04 |
| `restaurant.churned` / `restaurant.reactivated` | A | `reason` (internal, `churned` only); the row's actor names who did it | D-31 |
| `notify.price_digest_sent` | A (system) | `owner_user_id`, `changes_count`, `period_start`, `period_end` | D-41 |
| `subscription.recorded` | A | `paid_until` (manual record, D-39); the row's actor names who did it | D-04, D-39 |
| `subscription.grace_started` / `subscription.grace_ended` | A (system) | `grace_ends_at`; `grace_started` is also recorded when the extra days passed while the worker was down; `grace_ended` is recorded when the pause takes effect, followed by `menu.paused` | D-04 |
| `offer.window_changed` | A (system) | `item_id`, `change` (`started`, `expired`); recorded by the render that shows the change | D-20 |
| `publication.photo_blocked` (next phase, D-182) | A | `photo_version_id`, `missing` (`payment`, `usage_rights`) | D-22 publish gate |
| `trial.started` | A | `first_published_at`, `trial_days`, `trial_ends_at` | D-05 |
| `trial.end_moved` | A | `ends_at`; test restaurants only | D-04 |
| `probe.propagation_measured` | B + `ops_probe_runs` | `changed_at`, `visible_at`, `latency_ms`, `outcome` | PB-6 |
| `reconciliation.completed` | B + `ops_reconciliation_runs` | `restaurants_checked`, `checks_run`, `mismatch_count`. Checks: `snapshot_matches_baseline_and_live_fields`, `fast_update_matches_baseline`, `governed_fields_approved`, `no_unpublished_content_public`, `published_images_match_baselines` (S3 `media/published/` and the instance disk copy), `photo_assets_retained`, `offer_entry_valid` (every offer in the live snapshot refers to an existing price entry with a higher price; **[R]**) | PB-1, PB-3, PB-9, PB-10, RV-1, PH-1, PH-2 |
| `reconciliation.mismatch_found` | B + `ops_reconciliation_runs` | `restaurant_id`, `check`, `detail` | PB-3 (alert) |

### 4.8 QR, public traffic and performance

| Measurement | Class | Fields | Feeds |
|---|---|---|---|
| `qr.downloaded` | A | `format` (`png`, `svg`) | whether owners got their QR |
| `public.qr_redirected` (API log for `menuly.co.in/q/{code}`) | B | `kind` (`restaurant`, `table`), `restaurant_id`, `restaurant_status`, `status`; never the code, because a table's code opens that table | QR-8 (authoritative QR-open count, D-03) |
| `public.host_not_found` (API log) | B | `host_label` (truncated), `status` | BG-2 drill 6, mistyped slugs |
| Menu loads per restaurant (access-log roll-up) | C | `day_ist`, `restaurant_id`, `menu_loads`, `qr_redirects`, `bot_requests_excluded`, `status_5xx`, `bytes`, `p50/p95 duration_ms` | QR-8, QR-9 |
| API latency and errors per route | B (log fields `route`, `status`, `duration_ms`; the API 5xx rate is checked by `menuly-watch`, D-95) | `route`, `status_class`, `duration_ms` | QR-9 |
| Menu budgets per CI run | CI artifact `menu-budget` | `design`, `dishes`, `lcp` (ms), `total`, `script`, `answer`, `images`, `font` (bytes); accessibility is checked by axe in the journeys | QR-4, QR-5 |
| Uptime check run | B (uptime Lambda logs and its metric, D-92) | `restaurant_id`, `status`, `duration_ms` | QR-6 |
| In-venue time-to-menu | D (sheet) | `restaurant_code`, `date`, `device_model`, `network`, `signal_bars`, `seconds_to_readable`, `scanner_app` | QR-7 |
| QR placement | D (sheet) | `placement_id`, `restaurant_code`, `location`, `print_size_cm`, `installed_at`, `scan_test_result`, `light_condition` | QR-2 |

Team test scans inflate QR counts. Every planned team scan is logged in the field-test sheet with its time, and the weekly report shows those scans separately.

### 4.9 Photos and media (must-have, D-66) and later-stage events

Dish photos are in the thin release. Must-have events (those marked next phase belong to the photography package, D-182):

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `photography_job.created` / `photography_job.state_changed` (next phase, D-182) | A | `intake` (`restaurant_supplied`, `on_site`, `ai_generated`), `from`, `to`, `scheduled_start`, `assigned_to` | PH-7, PH-9 |
| `media.upload_requested` | A | `purpose` (`menu_source`, `menu_source_own`, `dish_photo`, `change_request_proof`, `logo`, `cover`), `declared_bytes` | PH-4 |
| `media.upload_validated` | A | `asset_id`, `detected_type`, `bytes`, `width`, `height`, `megapixels`, `sha256_prefix` | PH-1 |
| `media.upload_rejected` | B | `restaurant_id`, `reason`, `detected_type`, `bytes`, `megapixels` | PH-4 |
| `import.created` | A | `files`, `pages`, `locales`, `side` (`team`, `restaurant`) | D-137 |
| `import.extraction_completed` / `import.extraction_failed` | A | `pages`, `pages_failed`, `rows` (completed only) | D-137 |
| `import.row_reviewed` | A | `kind`, `decision` (`accepted`, `rejected`), `corrected`, `added`; never the text | ME-4 |
| `import.applied` | A | `categories`, `items`, `translations`, `not_added` (counts), `side` | D-137 |
| `ai_run.completed` | A | `provider`, `model`, `prompt_version`, `pages`, `latency_ms`, `error_code` when it failed; `input_tokens`, `output_tokens` and `cost_estimate_paise` only when the provider reports them | D-137 |
| `photo_task.state_changed` (next phase, D-182) | A | `item_id`, `from`, `to` | PH-7 |
| `photo_version.created` | A | `version_no`, `source` (`restaurant_original`, `ai_generated`), `source_asset_id`, `edited_asset_id` (null when not edited) | PH-5, PH-6 |
| `photo_version.integrity_checklist_completed` | A | `checklist` (all booleans) | PH-3 |
| `photo_version.removed` | A | `item_id`; the target is the version the dish showed. Also recorded for an open photo that the onboarding approval leaves out (doc 04 §5.5) | PH-6 |
| `media.renditions_generated` | A | `asset_id`, `formats[]`, `widths[]`, `ms` (to make them, storage left out) | performance |
| `service_record.updated` (next phase, D-182) | A | `kind`, `payment_state`, `usage_rights_status`, `agreement_signed` (bool) | D-22 |
| `founder_exception.recorded` (next phase, D-182) | A | `exception_id`, `rule` (`photo_payment`, `photo_usage_rights`), `approved_by`, `recorded_by` | D-22 |
| `restaurant.languages_changed` | A | `from`, `to` (language codes) | D-120 |
| `translation.created` / `translation.state_changed` | A | `locale`, `subject_type`, `origin` (`human` or `ai_draft`), `from` (null for a created one), `to`; never the text | D-17, D-51, D-64 |
| `vocabulary.label_approved` | A (platform) | `kind`, `code`, `locale`, `text_changed`; never the label | D-114 |
| `translation.marked_outdated` | A | `locale`, `subject_type`, `source_revision_id` (null for a category name); the actor is whoever changed the English | D-17, D-111 |

Approvals of photo versions use `approval.recorded` (§4.6); public release uses `media.renditions_released` (§4.7). Team editing time comes from the time log (`photo_editing`).

### 4.10 Operations and releases

| Event | Class | Key fields | Why |
|---|---|---|---|
| `release.deployed` | A (platform) | `git_sha`, `environment`, `migration_version`, `deployed_by` | Correlate metric changes and incidents with releases |
| `migration.applied` | A (platform) | `version`, `duration_ms` | Built in T13 (doc 06) |
| `job.failed` / `job.discarded` | B + metric | `kind`, `attempt`, `error_code`, `restaurant_id` | BG-3, PB-7 |
| `job.queue_depth` | B metric | `queue`, `depth`, `oldest_age_s` | worker stalls (BG-2 drill 4) |
| `data.exported` | A | `scope`, `requested_by` | export and DPDP requests |
| `db.break_glass_session` | E + PostgreSQL logs | GitHub issue with `engineer-intervention` label; PostgreSQL connection log | OP-1, OP-4 |

### 4.11 Tables and ordering

Every payload holds IDs, counts, fixed codes and amounts only, never a PIN, a phone's key, a customer's name or a text someone typed. The actor of a diner's event is `customer`, without any detail of the person.

| Event | Class | Key payload fields | Feeds (doc 08) |
|---|---|---|---|
| `table.created` / `table.renamed` / `table.removed` | A | `table_id` | setup |
| `ordering_settings.changed` | A | `ordering_on`, `order_route` (`staff_first`, `kitchen`) | setup |
| `cancel_rule.changed` | A | `from`, `to` (`staff`, `managers`, `until_cooking`) | permissions |
| `kitchen_locale.changed` | A | `from`, `to` (`en`, `kn`, `hi`, `ta`) | settings |
| `member.counter_access_changed` | A | `membership_id`, `from`, `to` | permissions |
| `table_visit.opened` / `table_visit.closed` | A | `table_id` | OP-1 |
| `table_phone.connected` | A | `table_id`, `via` (`pin`, `main_phone`) | OR-2, OR-15 |
| `table_phone.refused` / `table_phone.expired` / `table_phone.removed` | A | `table_id` | OR-2, OR-15 |
| `table_phone.main_changed` | A | `table_id` | |
| `table_phone.waiting_cleared` | A | `table_id`, `phone_count` | abuse |
| `table_pin.locked` | A | `table_id` | abuse |
| `order.placed` | A | `source`, `table_id`, `line_count`, `total_paise` | OR-1, OR-6, OR-7 |
| `order.confirmed` | A | `source` | OR-6 |
| `order.kitchen_marked` | A | `from`, `to` (`in_kitchen`, `being_made`, `ready`), `line_ids` | OP-1 |
| `order.served_changed` | A | `is_served` | |
| `order_line.takeaway_changed` | A | `order_id`, `takeaway_quantity` | |
| `order_line.cancelled` | A | `order_id`, `reason_code` (`sold_out`, `ordered_by_mistake`, `changed_mind`, `other`, `no_pin`, `refused`, `turned_away`, `ordering_off`) | OR-9 |
| `waiter_call.made` / `waiter_call.answered` | A | `table_id` | |

## 5. Sources and how each is configured

### 5.1 Application database (authoritative for Class A)

`audit_logs` gains the envelope columns (see the schema change in `05-database-design.md` §3.11). Small internal ops tables hold history that must outlive the 14-day journal:

- `ops_probe_runs` (`id`, `ran_at`, `probe`, `restaurant_id`, `latency_ms`, `outcome`, `detail`)
- `ops_reconciliation_runs` (`id`, `ran_at`, `restaurant_id`, `check`, `outcome`, `detail`)
- `public_traffic_daily` (`restaurant_id`, `day_ist`, `menu_loads`, `qr_redirects`, `bot_requests_excluded`, `status_5xx`, `bytes`, `p50_ms`, `p95_ms`, `source_log_files`, `computed_at`)

`public_traffic_daily` holds aggregates only; it never contains IP addresses or user agents.

### 5.2 Structured logs → journald and S3 (D-95)

- Go `slog` JSON to stdout of the systemd services `menuly-api` and `menuly-worker`, collected by journald on the instance; Caddy writes JSON access logs to the same journal; PostgreSQL logs there too. No CloudWatch Logs, no agent (D-95).
- Every line: `ts`, `level`, `msg`, `request_id`, `restaurant_id`, `user_id`, `route`, `status`, `duration_ms`, `app_version`, `env`. A line that needs a human gets an `alert` field with a lowercase key (for example `menu-consistency`, `job-backlog`); `menuly-watch` emails it (§7.2).
- Never logged: passwords, session tokens, cookies, reset/invite links, request bodies, full user agents. IP addresses are logged only by the API on authentication endpoints (security purpose); the Caddy access log holds no client IP address and no query string, neither of a request nor of the address a redirect names (a signed picture link).
- Retention: **180 days in `ap-south-1`** (see §9.3 for why), kept in two places (D-49, D-95): **14 days in journald** on the instance (at most 2 GB), read with `journalctl` and `jq` through Session Manager; and a **daily archive** (`menuly-logship`, 02:00 IST) of the previous IST day's journal, zstd-compressed JSON, in `s3://menuly-<account>-production/logs/journal/{yyyy}/{mm}/{dd}/`, with a **180-day lifecycle**. A failed upload emails through SNS; a missed day is re-uploaded while it is still in the journal.
- There are no custom CloudWatch metrics from the application. Request counts, latency and errors are computed from the logs (§5.4, §6.1).

### 5.3 CI

Each run of the browser journeys writes the figures of the public menu's budgets (QR-4) to a summary file, kept as a CI artifact for 90 days. GitHub Actions artifacts expire, so the record of truth is a copy in the S3 bucket under `reports/ci/{git_sha}/`, which the *Release* workflow makes (M12, with Monitoring).

### 5.4 Public traffic logs (Caddy access log, D-95)

- There is no CDN and no load balancer. Caddy's JSON access log (host, path without the query string and without the code of a printed QR, status, duration, bytes, user agent; no client IP address, no port, no `X-Forwarded-For`, no `X-Menuly-CSRF` and no `Referer` header, filtered by a `format filter` in the Caddyfile) goes to the journal and from there to the daily archive under `logs/` (180 days). Access to `logs/` is limited to the instance role (write only) and the platform-admin role. Every `GetObject` on `logs/` is recorded by CloudTrail, because the archives contain the IP addresses of dashboard users from the authentication logs (D-89).
- The `/q/{code}` response carries `Cache-Control: no-store`, so every scan reaches the API and is logged (`public.qr_redirected`). One address may scan 600 times a minute, so that nobody can inflate the count without limit. This is the authoritative QR count; the access log is the cross-check.
- A nightly worker job (`ops.traffic_rollup`, existing job framework) reads the previous IST day's Caddy access lines from the journal and writes `public_traffic_daily` (aggregates only). It recomputes the last 3 days each run. Known bot user agents are counted separately and excluded.

### 5.5 Synthetic checks

- **Uptime check (D-92 item 1, kept by D-95):** a small Lambda function (Go, arm64) started by EventBridge Scheduler **every 5 minutes**. Each run requests `/q/{code}` and the menu snapshot for every pilot restaurant directly from the public hosts, checks the redirect target and the expected restaurant name, retries a failed request once, logs one line per restaurant and publishes one custom metric: the number of failing restaurants in the run (`UptimeFailingRestaurants`). Its targets are the SSM parameter `/menuly/production/uptime/targets`. It uses a known user agent excluded from pilot traffic (F9). It runs outside the instance, so it still works when the instance is down. It does not render the page in a browser; Lighthouse in the browser journeys covers rendering (QR-4). Its own logs stay 7 days in CloudWatch Logs (the only log group, a few MB).
- **Propagation probe:** worker job, hourly, on the production `test` restaurant. It changes a price, polls the public snapshot through Caddy until the change is visible, records `latency_ms` in `ops_probe_runs`, then restores the price.
- **Reconciliation:** worker job, daily at 04:00 IST. It rebuilds each pilot restaurant's snapshot in memory and compares it with the current publication. It also checks that every governed field in the snapshot has an approval event, and that no hidden, archived or unapproved record is present.

### 5.6 Google Sheets (Class D)

One workbook, **"Menuly Pilot Records"**, owned by the company-managed Google Workspace account on `menuly.co.in` (confirmed, D-72; plan per D-48). Maintained by the **Pilot Operations Owner** (D-69). It holds reports, scorecards and operational logs only: menu data stays in PostgreSQL, photos in S3, application logs and backups in AWS. It is shared only with named team members and has these tabs:

| Tab | Columns | Validation |
|---|---|---|
| `roster` (restricted) | `restaurant_code`, `restaurant_id`, `name`, `segment`, `source_menu_items`, `first_contact_at`, `menu_source_received_at`, `go_live_at`, `owner_contact` | Codes unique; dates as dates |
| `time_log` | `entry_id`, `date_ist`, `team_member_code`, `restaurant_code`, `activity`, `phase` (`onboarding` / `recurring`), `minutes`, `notes` | Dropdowns for codes and activity (categories from doc 08 §3); minutes 1–600 |
| `support_log` | `ticket_id` (`SUP-0001`), `restaurant_code`, `reported_at_ist`, `reporter_role`, `channel`, `category`, `severity`, `summary`, `github_issue`, `first_response_at`, `resolved_at`, `team_minutes` | Dropdowns; `summary` must not contain phone numbers or customer details |
| `qr_placements` | see §4.8 | |
| `field_tests` | in-venue timings and team test scans (§4.8) | |
| `usability_sessions` | `session_id`, `restaurant_code`, `participant_role`, `task` (T1–T8), `result`, `seconds`, `hints`, `consent_recorded`, `notes` | `consent_recorded` must be `yes` |
| `interviews` | `restaurant_code`, `date`, `ease_prices`, `ease_review`, `ease_public_menu`, `stop_reasons`, `asked_team_for` | Ratings 1–5 |
| `scorecard` | weekly import (§6) | |

### 5.7 GitHub Issues (Class E)

- Labels: `severity/S1`–`S4`, `type/bug`, `type/incident`, `type/engineer-intervention`, `type/pilot-feedback`, `area/*` (onboarding, catalog, review, publishing, public-menu, qr, ops), `restaurant/R01`… for pilot codes.
- Issue templates: **Bug** (steps, expected/actual, release SHA, request ID, restaurant code); **Incident** (detection source, start/end in IST, restaurants affected, customer-visible impact, timeline, root cause, regression test, action items, CERT-In/DPDP reporting assessment); **Engineer intervention** (what was done, why the admin UI could not do it, follow-up issue); **Pilot feedback** (request, restaurant code, frequency; feedback is recorded, not built).
- No personal data in issues: use pilot codes and request IDs, never names or phone numbers.

## 6. Central pilot dashboard and weekly scorecard

### 6.1 Live operations view (phase 1: no dashboard, D-95)

Phase 1 has **no custom dashboard** and no log search service (D-95). The views come from free sources:

| View | Phase 1 source |
|---|---|
| Public menu availability per restaurant | Uptime metric and alarm in the CloudWatch console; the uptime function's logs (7 days) |
| Public request rate, 5xx, bytes | `public_traffic_daily` (nightly); for today, `journalctl -u caddy` and `jq` on the instance |
| API request rate, p95 latency, 5xx by route group | `journalctl -u menuly-api` and `jq` (saved commands in `infra/README.md`); the 5xx rate is also checked every 15 min by `menuly-watch` |
| Propagation probe latency (last 48 h) | `ops_probe_runs` |
| Publications created / failed; reconciliation mismatches | Ops tables; failures also raise the `menu-consistency` application alert (§7.2) |
| Job queue depth and oldest job age; job failures | Admin dashboard failed-jobs view (§9 of doc 03); backlog raises the `job-backlog` application alert |
| Login failures, throttles | `journalctl` and `jq` |
| Database size, connections, backup status | `psql` on the instance; `menuly-watch` alerts on a stale dump |
| Instance health: status checks, CPU and CPU credit balance | Automatic EC2 metrics in the console (no charge); memory and disk by `menuly-watch` |
| SES sends, bounces, complaints | SES console (default reputation metrics) |
| Application errors | `journalctl -u menuly-api -u menuly-worker` and `jq`; no error-tracking tool (D-26) |

### 6.2 Report pack

SQL views in the database, one per scorecard block, each named after the doc 08 metric ID it serves, for example `pilot_v_on3_time_to_first_publication` and `pilot_v_up3_self_updates`. A weekly worker job (Monday 06:00 IST) runs the views for the previous IST week (Monday 00:00 to Sunday 23:59:59 IST) and writes CSV files to `s3://menuly-<account>-production/reports/pilot/{yyyy}-W{ww}/`. The same command can be run on demand: `menuly report pilot --week 2027-W03`. A named team member imports the CSVs into the `scorecard` tab. This takes about 10 minutes and is automated later (L3 in §2).

### 6.3 Weekly restaurant-level scorecard (one row per pilot restaurant per week)

| Block | Columns | Source |
|---|---|---|
| Identity | `week`, `restaurant_code`, `segment`, `status`, `days_since_created`, `live_since` | DB + roster |
| Onboarding | `first_publication_at`, `working_days_to_publish` (ON-3), `team_minutes_to_publish` (ON-4) | DB + time log |
| Menu | `items_public`, `items_with_description` (ME-5), `items_changes_requested_pct` (ME-4), `entry_minutes_per_item` (ME-3) | DB + time log |
| Review | `reviews_sent`, `reviews_closed`, `median_hours_sent_to_decision` (RV-3), `reviews_pending_gt_5d`, `in_app_decision_pct` (RV-5), `reminders` (RV-6) | DB + time log |
| Publishing | `publications_by_trigger`, `publication_failures` (PB-7), `reconciliation_mismatches` (PB-3), `rollbacks` | DB + ops tables |
| Updates | `live_updates_total`, `live_updates_by_restaurant_pct` (UP-3), `self_update_days` (UP-4), `mobile_update_pct` | DB |
| Public | `qr_redirects`, `menu_loads`, `team_test_scans`, `status_5xx`, `availability_pct` (QR-6), `p95_duration_ms` | ops tables + uptime check + field tests |
| Effort & support | `team_minutes_total` and by activity (OP-2, OP-5), `support_contacts` (OP-3), `engineer_interventions` (OP-4) | Sheets + GitHub |
| Quality | `open_S1`, `open_S2`, `new_S3_S4` (BG-1, BG-8), `incidents` | GitHub |
| Gate status | `M_criteria_status` (green/red per doc 08 M IDs), `notes` | computed + reviewer |

`in_app_decision_pct` (RV-5) counts approvals by `approvals.channel` and `approver_capacity`: in-app is a `restaurant_approver` approval with `in_app_save_and_approve` or `in_app_review`; external is `external_recorded`. Approvals on the restaurant's behalf (`menuly_on_behalf`), a Platform Owner's own edit (`platform_owner_own_edit`) Menuly language approvals (`menuly_language_approver`) and changes on request (`menuly_on_request`) count in neither class and are reported apart, so the share is in-app ÷ (in-app + external). **[R]**

A **programme summary** row aggregates all restaurants (medians and counts) and adds platform-wide values: propagation p95, uptime-check availability, Lighthouse trend, job failure rate.

## 7. Error tracking, alerts, incident history and audit trails

### 7.1 Error tracking (D-26)

- **The application logs** (journald, archived to S3) are always the primary source for backend errors; alerts come from §7.2.
- **No Sentry in the pilot** (D-26, founder's choice): errors are found in the application logs only. Sentry is reconsidered after the pilot.
- Dashboards and the public menu send errors to a small `/api/client-errors` endpoint that writes structured logs (rate-limited, no identifiers).
- Public-menu errors never carry user identifiers: only release, route, browser family and error fingerprint.

### 7.2 Alerts (→ SNS → email to the primary support contact and the founder; D-95)

During support hours (Monday–Saturday, 9 AM–9 PM IST) the primary support contact acknowledges and escalates S1 alerts immediately to the founder (technical escalation owner, D-67). Outside support hours S1 alerts go to the founder by phone (D-47, confirmed); the path is tested before launch. Alerts are sent by email through SNS to a dedicated alert address; the founder's phone gives that address high-priority push notifications that sound out of hours (D-47; no added cost). Email delivery is not guaranteed, so the path is tested before launch (F35b) and after any phone or mail-app change.

| # | Alert | Source and condition | Severity |
|---|---|---|---|
| 1 | Public menu down | CloudWatch alarm on the uptime metric: a failing restaurant (after its one retry) in 2 of 3 runs, **or no uptime data** (missing data treated as failing; covers a stopped checker) | S1 |
| 2 | Instance status check failed | CloudWatch alarm; action: reboot the instance | S1 |
| 3 | System status check failed | CloudWatch alarm; action: EC2 automatic recovery | S1 |
| 4 | On-instance check (`menuly-watch`, every 15 min; each problem emailed at most once every 6 h) | Root disk above 80 %; available memory below 10 % for 15 min; a failed `menuly-*`, Caddy or PostgreSQL unit; newest database dump older than 2 h; a certificate of the apex, `app.` or `admin.` missing or expiring within 14 days; **API 5xx** above 1 % (and at least 5) of API and QR requests in 15 min; **application alerts** from log lines with an `alert` field: `menu-consistency` (`publication.failed` with no later success within 15 min, propagation probe latency > 60 s on 2 consecutive runs or probe failed, reconciliation `mismatch_count > 0`) and `job-backlog` (oldest job older than 10 min). Also by email: a failed hourly dump (`menuly-backup`) or daily log upload (`menuly-logship`) | S1 for API 5xx and menu consistency until triaged, S2 otherwise |
| 5 | Cost | AWS Budgets: 50 % and 80 % of the 33 USD monthly budget actual, 100 % forecast (D-95) | S3 |

`menuly-watch` runs on the instance, so it is silent while the instance is down; alerts 1–3 cover that case.

**Not alerted in phase 1 (D-95):** API p95 latency (from logs, reviewed weekly; measured in V3); login-failure spikes (logs, in-app throttling unchanged); database connections (pools sized well below `max_connections`, checked in V3); SES bounce and complaint rates (SES reputation metrics and AWS account notifications, checked weekly); surplus CPU credit charges (AWS Budgets).

Every alert is triggered once before go-live to prove delivery (doc 08 BG-3).

### 7.3 Incident history

Every S1/S2 event and every triggered S1/S2 alarm gets a GitHub `type/incident` issue, opened immediately and completed within 5 working days, using the template in §5.7. The incident's `request_id`s, `event_id`s and release SHA link the issue to logs and audit records. Incidents are never deleted.

### 7.4 Audit trails

| Trail | What it records | Integrity |
|---|---|---|
| `audit_logs` | All Class A domain events | Application roles have no `UPDATE`/`DELETE`; only the migrator owns the table |
| AWS CloudTrail | All AWS management actions (IAM, S3 policy, EC2, SSM). S3 data events: read-only `GetObject` on the `logs/` prefix only (D-89), so log uploads, the trail's own files and every other prefix create no data events | Trail to the bucket under `cloudtrail/` (kept 1 year), log file validation on |
| PostgreSQL logs | `log_connections`, `log_disconnections`, DDL statements (`log_statement = 'ddl'`) to the journal | 180 days (14 in journald, then the daily S3 archive, §5.2) |
| Break-glass access | Any human database session requires a `type/engineer-intervention` issue opened before access, read-only role by default, write role only with founder approval recorded in the issue | Reviewed weekly against the PostgreSQL connection log |
| GitHub | Code, deploys (`release.deployed`), issue history | GitHub's own history |

## 8. Retention, backups, exportability and recovery

### 8.1 Retention schedule (proposal; legal confirmation required, D-31)

| Data | Retention | Basis |
|---|---|---|
| `audit_logs` (domain events) | At least 3 years | Accountability, approval evidence, product history |
| Workflow tables, publications (content publishes) | Life of the restaurant account, then per D-31 | Product data |
| Public snapshots | 90 days; after that only the live one and the last of each version (doc 05 §3.8) | Reproducible from their baseline and the audit log |
| `public_traffic_daily`, ops tables | Life of the pilot + 3 years (aggregates, no personal data) | Future decisions |
| Application, Caddy access and PostgreSQL logs (the API's authentication logs contain dashboard users' IPs; the Caddy access log holds none) | 14 days in journald + 180 days as daily S3 archives (D-95) | CERT-In directions (§9.3); minimisation |
| CloudTrail | 1 year | Security |
| CloudWatch metrics (uptime, EC2) | AWS default (up to 15 months at reduced resolution) | Trends; important series also in ops tables |
| CI metrics in S3 | Indefinite (tiny) | Performance history |
| Error tracker events | 90 days (vendor plan default) | Debugging |
| Google Sheets | Life of pilot + 3 years, then review | Pilot evidence |
| Usability session notes | Life of pilot + 3 years | No recordings kept beyond 90 days after the pilot ends |
| Sessions, tokens | Purge 30 days after expiry | Minimisation |

If counsel confirms that the DPDP Rules require some logs to be kept for at least one year (§9.2), the 180-day values above are raised to one year for those logs only.

### 8.2 Backups (D-27)

| What | How | Retention |
|---|---|---|
| PostgreSQL | `pg_dump -Fc` every hour (`menuly-backup`) to `s3://…/backups/db/`; `menuly-watch` alerts if the newest is older than 2 h | 14 days |
| PostgreSQL | A dump before every production migration (taken by `menuly-deploy`) | 14 days (same prefix) |
| Whole root volume (database, media copy, configuration) | Daily EBS snapshot by Data Lifecycle Manager | 7 snapshots |
| PostgreSQL | Monthly long-term copy: the first dump of each month copied to `reports/archive/db/` **[R]** | 12 months |
| PostgreSQL | Final dump at pilot end, copied to `reports/archive/db/` | 3 years |
| S3 bucket | Versioning; deletes need the platform-admin role (the instance role deletes only under `media/`) | Noncurrent versions 30 days under `media/` |
| Google Sheets | Version history, plus a weekly `.xlsx` export to `s3://…/reports/archive/sheets/` | Life of pilot + 3 years |
| GitHub Issues | Monthly export via `gh api` (issues, comments, labels) as JSON to `s3://…/reports/archive/github/` | Life of pilot + 3 years |
| Alarm, budget and infrastructure definitions | Defined in OpenTofu, so they are in the repo | Permanent |

### 8.3 Exportability

All pilot data can be exported without vendor tools:
- Weekly CSV report pack (§6.2).
- Full logical database dump (hourly; monthly long-term copy).
- Per-restaurant export by a documented SQL script (`scripts/export-restaurant.sql`): profile, menu, revisions, publications and audit events as JSON/CSV. This is an internal script, not a product feature, and each use emits `data.exported`.
- Sheets as `.xlsx`, GitHub as JSON.

### 8.4 Recovery and drills

| Drill | Before go-live | Repeat |
|---|---|---|
| Restore the newest hourly dump into a scratch database (`menuly-restore`, or locally); **measure actual RPO** (newest marker row recovered vs the chosen failure point) and **actual RTO** (incident declared → application serving verified data); verify `audit_logs` continuity and run the isolation suite. Targets per D-27: RPO ≤ 1 h, RTO ≤ 4 h | Yes (doc 08 BG-2) | Quarterly |
| Restore one Sheets tab from version history and from the S3 export | Yes | Once |
| Restore a deleted S3 object from a noncurrent version | Yes | Once |
| Rebuild the instance from OpenTofu and restore from S3 (doc 10 §4.3) | Yes (V4) | After major changes |
| Rebuild `public_traffic_daily` for a past day from the archived access log and compare with stored values | Yes | Monthly (also a data-quality check) |

## 9. Privacy and legal requirements in India

Counsel confirms everything in this section before Menuly scales beyond the pilot (D-96); there is no counsel review for the pilot. No compliance claims are made.

### 9.1 Personal data inventory

| Data subject | Data | Where | Purpose |
|---|---|---|---|
| Restaurant owners and staff | Name, email, phone (optional), role, login times, device class, IP on auth events, actions in audit log | DB, logs | Account, security, accountability, pilot measurement |
| Restaurant owners | Contact details, support conversations, interview answers, usability observations | Sheets (restricted tabs) | Support and pilot evaluation |
| Menuly team | Name, role, actions, time log entries | DB, Sheets | Operations and capacity measurement |
| Menu visitors (customers) | User agent in the Caddy access log (no IP address, no query string); no identifiers, no cookies, no localStorage ID for reading the menu | Logs bucket (180 days) | Security, reliability, aggregate traffic counts |
| Diners who order | A random key on the phone for one visit; an optional phone number (D-132); takeaway: name and phone number | DB, 30 days (doc 05 §6) | The order and its bill |
| Joined customers | Phone number, agreement, spend and coupons at one restaurant, last visit (D-177, D-178) | DB, until they leave or 12 months after the last visit | Bill, coupons and offers on WhatsApp |

### 9.2 Digital Personal Data Protection Act, 2023 and DPDP Rules, 2025

The Act's obligations commence in phases under the Rules. Check which provisions are in force on the pilot launch date. Points that shape this plan:

1. **Notice and lawful basis.** Owners, staff and team members get a clear notice of what is recorded and why (including the audit log and the time log), with consent where required. Account data the owner provides for the service may fall under the Act's "legitimate uses"; counsel to confirm.
2. **Visitors.** The Caddy access log keeps no client IP address and no query string; the user agent may still be personal data. The privacy notice on the public menu (PRD FR-10.7) must describe this logging. Counsel to confirm the basis for processing it.
3. **Children.** The Act restricts tracking and behavioural monitoring of children. We cannot know a visitor's age. This is a key reason the thin release uses no persistent visitor identifiers, and why L1 needs a privacy review first. Saved spend and offers for joined customers (D-177 to D-179) touch this rule: the advice before the first restaurant covers customers under 18 (doc 12 §1.2a, X4).
4. **Purpose limitation and minimisation.** Traffic is reduced to aggregates nightly. Raw logs are kept only for security and legal retention, access-restricted, and never joined to individuals.
5. **Reasonable security safeguards.** Encryption at rest (EBS, S3) and in transit, access control, access logging (CloudTrail, PostgreSQL logs), backups. The Rules also include log-retention provisions (reported as at least one year for certain logs). Counsel to confirm whether these apply and reconcile them with the 180-day values in §8.1.
6. **Breach notification.** A personal data breach must be reported to the Data Protection Board and to affected individuals as the Rules prescribe (an initial intimation without delay and a detailed report within a set period, reported as 72 hours). The incident template includes this assessment.
7. **Erasure.** Delete personal data when its purpose ends, per the retention schedule, and handle access/correction/erasure requests from owners and staff (the per-restaurant export script supports access requests).
8. **Grievance contact.** Publish a contact for privacy requests in the privacy notice.
9. **Processors and transfers.** AWS (`ap-south-1`, Mumbai), Google Workspace and GitHub process personal data on our behalf. The Act allows transfers outside India except to countries the government restricts. Keep primary data in India; send vendors only what they need (pseudonymous codes in GitHub and Sheets, scrubbed error events).

### 9.3 CERT-In Directions (April 2022)

1. Specified cyber incidents must be reported to CERT-In **within 6 hours** of noticing them. The incident template includes this check.
2. ICT system logs must be kept for a **rolling 180 days within Indian jurisdiction**. That is why application, access and database logs are kept for 180 days in `ap-south-1`.
3. System clocks must be synchronised to an approved NTP source. AWS services use the Amazon Time Sync Service; counsel or a security adviser should confirm this is acceptable.

### 9.4 IT Act, 2000 and SPDI Rules, 2011

Until the DPDP provisions fully replace them, the SPDI Rules treat passwords as sensitive personal data. Passwords are stored only as Argon2id hashes, never logged and never exported.

### 9.5 Consent records for pilot research

- Usability sessions: written or recorded consent before the session (`consent_recorded = yes`). Screen recordings, if any, capture the phone screen only (no faces or voices unless separately agreed) and are deleted 90 days after the pilot ends.
- Team time log: team members are told what is recorded and why.

## 10. Observability cost estimate (expected pilot usage)

Assumptions: 10 pilot restaurants, ~300 menu loads per restaurant per day, light dashboard use, `ap-south-1`. Figures are estimates. The whole bill is in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md) §0; the accepted AWS calculator figure (V1, passed) is ≈ ₹2,380 a month.

| Item | Volume assumption | Approx. monthly (USD) |
|---|---|---|
| Logs in journald | On the instance disk (≤ 2 GB) | 0 extra |
| Daily log archives in S3, 180 days | ~1–3 GB/month compressed, up to ~5 GB stored | ~0.1 (inside the S3 line of doc 10) |
| CloudWatch: 3 alarms, 1 custom metric, uptime function logs (7 days) | — | ~0.7 |
| Uptime check (D-92 item 1) | Lambda every 5 min (8,640 runs) and EventBridge Scheduler | ~0.05 |
| CloudTrail (management trail; `GetObject` data events on `logs/` only) | Management events: no charge; few data events | ~0.01 |
| Database dumps (14 days) and EBS snapshots (7) | ~2 GB of dumps; incremental snapshots | ~0.5 (in doc 10 §0) |
| SNS email | Few hundred messages | ~0 |
| Sentry | Not used in the pilot (D-26) | **0** |
| Google Workspace (D-48) | 2 seats on the lowest suitable plan (set up) | Plan and price verified by the founder (evidence with P10); outside AWS |
| GitHub | Existing account | 0 extra |
| **AWS observability total** | | **about 1 per month** |

Cost risks to avoid: re-adding CloudWatch Logs for the application, a browser-based Synthetics canary, custom metrics with high-cardinality dimensions, and logging request bodies.

## 11. Preventing missing, duplicate or inconsistent measurements

| Risk | Control |
|---|---|
| A state change without an event | Events are written in the same transaction as the change through one `audit.Record(tx, …)` helper. A test per state-transition function asserts exactly one event of the expected name. A CI check fails if a service method that writes a governed table does not call the helper |
| An event without a state change | Same transaction: a rollback removes both |
| Duplicate events (retries, double clicks) | `event_id` unique constraint; idempotency keys on mutating endpoints; a job retry that re-runs a transaction generates no duplicate because the first commit already happened |
| Unregistered or malformed events | Registry with a JSON schema per `event_name` + `event_version`; payload validated before insert; unknown names rejected in tests |
| Clock inconsistency | Database clock for Class A, server clock for Class B, both UTC. Client time is never used for metrics. A single SQL function converts to IST for reporting |
| Double counting in aggregates | Rollups recompute whole days from raw data (`DELETE` + `INSERT` for that day in one transaction), never increment counters. Reruns are idempotent |
| Missing access-log lines | Nightly roll-up recomputes the last 3 days; QR counts come from API logs (authoritative); a weekly check compares API QR counts with the access-log QR counts and flags differences above 5% |
| Test, demo and team traffic in pilot metrics | `restaurants.kind` filter in every view; internal actors are separated; planned team test scans are logged and reported separately; the uptime check and probe use the `test` restaurant or a known user agent that is excluded |
| Bots inflating traffic | Known-bot user agents excluded and counted separately; the excluded count appears in the scorecard so the filter is visible |
| Metric definitions drifting | Each view is named after its doc 08 metric ID; definitions change only by a reviewed change to the view and doc 08, with a version note in the scorecard |
| Manual records incomplete | Sheets dropdowns and ranges; weekly completeness check: every team member has time entries for every working day, every support ticket has `resolved_at` or an open reason, every go-live has QR placement rows |
| Sheets and DB disagree on identity | Only `restaurant_code` + `restaurant_id` from the roster are used; the report pack outputs both |
| Silent loss of logs | The public-menu-down alarm treats missing uptime data as failing; `menuly-logship` emails when a daily upload fails (§5.2); the weekly completeness check confirms that the previous week's seven archives exist in `logs/journal/` |
| Event gaps after restore | Restore drill checks `audit_logs` id continuity and that the latest publication matches the reconciliation result |

## 12. Decision status

| Item | Status |
|---|---|
| Overall approach, sources of truth, envelope fields, data separation, dashboard + scorecards, alert testing, incident records, audit trails, controlled DB access, backups and drills, reproducible reports | **Confirmed** (D-70, D-95) |
| First pilot collects only restaurant-level QR opens and menu visits | **Confirmed** (D-23) |
| Pilot Operations Owner runs weekly reporting and completeness checks | **Confirmed** (D-69) |
| Company-managed Google account owns the workbook | **Confirmed** (D-72); Workspace with 2 seats and group addresses, set up (D-48) |
| Error tracking: application logs only; no Sentry in the pilot | **Confirmed** (D-26) |
| Unique visitors in later stages: device-local first-visit flags, only after legal review | **Confirmed** (D-23); legal review is a gate |
| Log retention 180 days (14 in journald + daily S3 archives, D-95); audit/approvals ≥ 3 years | **Confirmed as working values** (D-49); counsel before scaling (D-96) |
| Legal review of §9 | **Before scaling**, not before the pilot launch (D-71) |
| Out-of-hours emergency contact for S1 alerts: the founder by phone, tested before launch | **Confirmed** (D-47) |
| Monitoring and alerting (the §7.2 set), incident procedures, cost tags, monthly cost review, AWS Budgets | **Confirmed** (D-78) |
| Language usage and dish-detail browsing answered through interviews only; no such analytics in the first pilot | **Confirmed** (D-23) |
| Emergency corrections by fast update or rollback, reaching visitors within a minute (no CDN) | **Confirmed** (D-46) |
| Lambda uptime check every 5 min; no custom dashboard | **Confirmed** (D-92, D-91) |
| Cost target below ₹4,000/month in total; observability as in §5–§7 | **Confirmed** (D-95) |
| Logs: 14 days in journald plus daily S3 archives kept 180 days | **Confirmed** (D-95, D-49) |

## 13. Implementation checklist (F)

Every item is **must-have before the first restaurant goes live** unless marked *later*. "Verify" is the evidence the Pilot Operations Owner or founder checks before signing off launch gate G5 (doc 12).

### 13.1 Event coverage
| # | Task | Verify |
|---|---|---|
| F1 | Event registry (`internal/audit/registry.go`) with JSON schema per event for §4.4–4.10 | CI test lists every registered event and its schema |
| F2 | `audit.Record(tx, …)` used by every state-changing service method | CI check: each service method writing governed/fast-update/publishing/photo tables calls it; per-transition unit tests assert exactly one event |
| F3 | Envelope fields populated (event ID, server time, restaurant, actor, role, source app, device class, request ID, release SHA) | Integration test inserts one of each event and checks no required field is null |
| F4 | `release.deployed` emitted by every deploy | Deploy log shows the event with the git SHA |
| F5 | Approval events carry approver, recorder, channel, evidence and content hash | Test: external approval without evidence or with recorder = approver is rejected and logged as a validation failure |
| F6 | Publishing events distinguish baseline activation and public snapshot renders by trigger | End-to-end test: approve → publish → fast update → rollback produces the expected sequence |

### 13.2 Data hygiene
| # | Task | Verify |
|---|---|---|
| F7 | `restaurants.kind` with default `test`; only holders of `restaurants.create` (Platform Owner, Menuly Admin) set or change it, D-105 | Permission test (`TestKindChangeRecordsEvent`); event `restaurant.kind_changed` |
| F8 | All report views filter `kind = 'pilot'` and separate internal actors | Report test with mixed fixture data returns only pilot rows |
| F9 | Uptime check and probe use the `test` restaurant or an excluded user agent | Weekly report shows zero uptime-check traffic in pilot rows |
| F10 | Team test scans logged in `field_tests` | Scorecard shows `team_test_scans` column |

### 13.3 Logs, metrics, alerts, saved queries
| # | Task | Verify |
|---|---|---|
| F11 | Structured JSON logs with redaction; journald 14 days and 2 GB; daily `menuly-logship` upload to `logs/journal/` with a 180-day lifecycle (§5.2) | Log sample review: no tokens, cookies, bodies; journald and lifecycle settings checked; one day's archive downloaded and read; a forced upload failure sends the email |
| F12 | `alert` log field for `menu-consistency` and `job-backlog` (§7.2); all other measurements (requests by route group, publications, jobs, probe, reconciliation, logins) as structured log fields | Each application alert raised once on the rehearsal and emailed by `menuly-watch` |
| F13 | All alerts in §7.2 created | **Each alert triggered once**; email received by support contact and founder |
| F14 | Saved `journalctl`/`jq` commands for the §6.1 views in `infra/README.md` (no dashboard in phase 1, D-95) | Each command run once on the rehearsal; output attached to the launch-gate record |
| F15 | Error tracking per D-26 outcome | Test error from API, worker, each dashboard, public menu appears with release SHA and without identifiers |

### 13.4 Public traffic
| # | Task | Verify |
|---|---|---|
| F16 | `menuly.co.in/q/{code}` returns 302 with `no-store`; each open logged | Ten test scans → ten `public.qr_redirected` log lines |
| F17 | Caddy access log in the journal and in the daily archive; 180-day lifecycle on `logs/`, 1 year on `cloudtrail/`; access to `logs/` restricted | Bucket policy and lifecycle reviewed; a test `GetObject` on `logs/` appears in CloudTrail and one on another prefix does not (D-89) |
| F18 | Nightly `ops.traffic_rollup` (recomputes last 3 days) | Rebuild of a past day from the archive matches stored values (report-accuracy check) |
| F19 | API vs access-log QR-count cross-check | Weekly check runs; difference reported |

### 13.5 Checks and probes
| # | Task | Verify |
|---|---|---|
| F20 | 5-minute Lambda uptime check across all pilot restaurants (D-92) | Check green; failure alarm, a wrong restaurant name and the missing-data case tested |
| F21 | Hourly propagation probe on the `test` restaurant | `ops_probe_runs` shows p95 ≤ 60 s for 7 days before launch |
| F22 | Daily reconciliation with all checks in §4.7 | Seeded mismatch (test restaurant) raises the alarm |
| F23 | Outage behaviour (D-95): API stopped → Caddy serves the static error pages; instance stopped → uptime alarm fires | Both cases run once on the rehearsal; screenshots and the alarm email recorded |

### 13.6 Reports and scorecards
| # | Task | Verify |
|---|---|---|
| F24 | SQL views named after doc 08 metric IDs (including PH-*, RV-8) | Views return expected values on fixture data |
| F25 | Weekly CSV job (Monday 06:00 IST) to private S3; `menuly report pilot --week` on demand | Re-running the same week produces byte-identical CSVs (no double counting) |
| F26 | Google Sheets workbook with validation, owned by the company account | Pilot Operations Owner imports a dry-run week end to end |
| F27 | GitHub labels and templates (§5.7) | Templates visible in the repository |

### 13.7 Audit, access and backups
| # | Task | Verify |
|---|---|---|
| F28 | `audit_logs` and `approvals` append-only for app roles | Privilege test: UPDATE/DELETE denied |
| F29 | CloudTrail on, log file validation on | Trail status checked |
| F30 | PostgreSQL connection and DDL logging to the journal | Test connection appears in the journal and in the next daily archive |
| F31 | Break-glass procedure documented; read-only DB role default | Dry run with a GitHub `engineer-intervention` issue |
| F32 | Hourly dumps, pre-migration dump, daily EBS snapshots, monthly long-term copy, S3 versioning | Settings checked; first dump, snapshot and monthly copy present |
| F33 | Restore drills (§8.4) | Drill records with timings in the runbook |
| F34 | Weekly Sheets export and monthly GitHub export to the archive | First exports present |
| F35 | Automatic pause at trial end, closing of restaurant dashboard access after the recovery period (D-04) and paid-lapse grace (D-04) emit their events and alert the team | Test restaurants with back-dated trial and back-dated paid period: menu pauses at day 30; after recovery the menu stays paused and restaurant sessions are revoked and refused; pauses after 7-day grace; a pilot subscription (D-93) prevents the day-30 pause; events present |
| F35a | Offer start/expiry re-render (D-20) | Test offer with a past `valid_to` disappears from the public snapshot within the propagation target; `offer.window_changed` present |
| F35b | Out-of-hours S1 path to the founder by phone (D-47): alarm email to the dedicated alert address raises a high-priority push on the founder's phone | Test alarm outside support hours received audibly on the phone and recorded |
| F36 | Emergency correction path (D-46): a wrong price fixed by fast update reaches the public menu within 60 s | Timed on the rehearsal with the `test` restaurant |
| F37 | AWS Budgets alert and cost-allocation tags active (D-78) | Test budget threshold notification received |

### 13.8 Later (not before go-live)
L1–L10 in §2.
