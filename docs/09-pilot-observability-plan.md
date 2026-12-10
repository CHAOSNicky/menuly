# 09 — Pilot Observability & Data Collection Plan (Thin End-to-End Release)

**Status:** Draft for founder review.
**Applies to:** the thin pilot release defined in [`08-pilot-success-criteria.md`](08-pilot-success-criteria.md) §1.
**Scope guard:** no product features are added. Everything here is either instrumentation inside workflows that already exist in the thin release, AWS configuration, internal scripts and jobs, or team process (Google Sheets, GitHub Issues).
**Legal note:** Section 9 summarises Indian requirements as I understand them. It is not legal advice. Counsel must confirm it before launch.

---

## 1. Principles

1. **Collect as much as possible about the system and about business users' work.** This covers every state change, failure, latency and team action.
2. **Collect as little as possible about anonymous customers.** This follows confirmed guardrail #12 ("do not over-collect customer analytics data") and the DPDP Act's restrictions on tracking children, whose age we cannot know. The thin release stores **no persistent identifier** for menu visitors.
3. **One authoritative source per measurement.** Every metric in doc 08 maps to exactly one primary source. Other sources are cross-checks only.
4. **Record facts at the moment they happen, on the server.** Domain events are written in the same database transaction as the change they describe. Client clocks are never authoritative.
5. **Never lose the raw record within the retention period.** Aggregates can always be recomputed from raw records, so reports are reproducible.
6. **Pseudonymise outside the database.** GitHub Issues and Google Sheets use pilot codes (`R01`…`R10`) rather than restaurant or person names. One access-restricted roster maps codes to identities.

## 2. Must-have before the first restaurant goes live vs useful later

| # | Must-have before go-live | Section |
|---|---|---|
| M1 | Domain event envelope and thin-release event catalogue, written transactionally to `audit_logs` | 4, 5 |
| M2 | `restaurants.kind` flag (`pilot`, `test`, `demo`, `internal`) so test data never enters pilot metrics | 4.3 |
| M3 | Structured JSON logs with request, restaurant, user and release identifiers; no secrets; 180-day retention | 5.2 |
| M4 | CloudWatch metrics (via Embedded Metric Format in logs), alarms, SNS email alerts, and an ops dashboard | 7 |
| M5 | External uptime canary (every 5 min, all pilot restaurants), hourly propagation probe, daily reconciliation job | 5.5 |
| M6 | CloudFront and ALB access logs to S3 in `ap-south-1`; nightly rollup into Postgres; `/q/{code}` served uncached so the API logs every QR redirect | 5.4 |
| M7 | Error tracking for API, worker and both dashboards (decision D-26) | 7.1 |
| M8 | CloudTrail enabled; RDS connection logging; a break-glass procedure for direct database access | 7.4 |
| M9 | Google Sheets workbook (roster, time log, support log, QR placements, field tests, usability sessions) with data validation | 5.6 |
| M10 | GitHub labels and issue templates (bug, incident, engineer intervention, pilot feedback) | 5.7 |
| M11 | Weekly report pack (SQL views + scheduled CSV export) and the scorecard sheet | 6 |
| M12 | Lighthouse CI results persisted beyond CI artifact expiry | 5.3 |
| M13 | Backups (PITR, pre-migration snapshots, monthly logical export), S3 versioning and one restore drill | 8 |
| M14 | Privacy baseline: data inventory, notices, consent for usability sessions, team notice for the time log, access control, incident and breach procedure | 9 |
| M15 | Data-quality checks: event registry tests, completeness checks, exclusion rules | 11 |

| # | Useful later (not before go-live) | Trigger |
|---|---|---|
| L1 | Customer-side events (dish views, category views, language choice) and real-user performance (Web Vitals) | Stage 5 analytics, after D-23 and privacy review. **The thin release cannot measure which dishes customers view.** Measuring that in this pilot would be a scope change for you to decide |
| L2 | Per-message email delivery tracking (SES event destination) | If invitation or reset problems appear |
| L3 | Automated import of the weekly CSVs into Google Sheets (Sheets API) | If the manual import becomes a burden |
| L4 | Athena tables over CDN logs for ad-hoc queries | First ad-hoc question the rollup cannot answer |
| L5 | Distributed tracing (OpenTelemetry / X-Ray) | When latency causes cannot be found from logs |
| L6 | Cross-region backup copies to AWS Hyderabad (`ap-south-2`), which keeps data in India | Before scaling beyond the pilot |
| L7 | S3 Object Lock on the audit/log archive | Before scaling, or if counsel requires tamper-evidence |
| L8 | Photography, media, AI and translation events (catalogue in §4.9) | When Stages 3–4 ship |
| L9 | Alert routing to chat or phone | When on-call is formalised |
| L10 | Self-service data export for restaurants | Post-pilot product decision |

## 3. Event classes

| Class | What | Where written | Guarantee |
|---|---|---|---|
| **A — Domain events** | Committed business state changes (created, updated, approved, published) | `audit_logs` table, same DB transaction as the change | Exactly one event per committed change. No event if the change rolls back |
| **B — Operational events** | Things that did not change state or happened outside a transaction: failed logins, edit conflicts, failed publications, probes, job failures, requests | Structured logs → CloudWatch Logs; key ones also as CloudWatch metrics; selected ones also persisted to ops tables | At-least-once; complete within log retention |
| **C — Edge traffic** | Every public HTTP request seen by CloudFront and the ALB | CDN/ALB access logs in S3, then a nightly rollup into Postgres | Best effort: AWS delivers CloudFront standard logs on a best-effort basis, so treat counts as approximate and cross-check with Class B |
| **D — Manual records** | Work and observations that happen offline: team time, support contacts, QR placements, in-venue tests, usability sessions, interviews | Google Sheets | As complete as the process discipline (checked weekly, §11) |
| **E — Issues and incidents** | Bugs, incidents, engineer interventions, feedback | GitHub Issues | Permanent history |

## 4. Event specification

### 4.1 Naming convention

`<entity>.<past_tense_action>` in lowercase snake case, for example `item.live_updated` or `publication.failed`. Names are registered in one Go file (`internal/audit/registry.go`). An unregistered name fails tests (§11). This catalogue supersedes the initial list in `04-domain-model.md` §8.

### 4.2 Common envelope (every Class A event)

| Field | Type | Required | Notes |
|---|---|---|---|
| `event_id` | uuid (v7) | yes | Generated once by the application; unique; used for deduplication |
| `event_name` | text | yes | Registered name |
| `event_version` | int | yes | Bumped when the payload shape changes |
| `occurred_at` | timestamptz | yes | Database clock (`clock_timestamp()`), stored in UTC |
| `restaurant_id` | uuid | yes, except platform events | Platform events (no tenant) are explicitly marked `platform` in the registry |
| `actor_kind` | text | yes | `internal`, `restaurant`, `system` |
| `actor_user_id` | uuid | if a user acted | |
| `actor_role` | text | if a user acted | Role **at the time of the action** (`owner`, `manager`, `staff`, `platform_admin`, `operations`, `content_editor`, …) |
| `source_app` | text | yes | `admin`, `restaurant`, `public`, `worker`, `cli` |
| `device_class` | text | if a user acted | `mobile`, `tablet`, `desktop` (derived from user agent; the raw user agent is not stored) |
| `request_id` | text | if from a request | Joins the event to its log lines |
| `correlation_id` | uuid | optional | Groups related events (a review request, a publication run, an import) |
| `target_type`, `target_id` | text, uuid | yes for entity events | |
| `channel` | text | for decisions | `in_app`, `recorded_on_behalf`, `owner_self`, `system` |
| `app_version` | text | yes | Git SHA of the running release |
| `payload` | jsonb | yes (may be `{}`) | Event-specific fields below; validated against the registered schema |

All payload money values are in paise. All durations are in milliseconds (`_ms`) or seconds (`_s`), as the field name states.

### 4.3 Pilot data hygiene fields (in existing tables)

- `restaurants.kind` ∈ `pilot`, `test`, `demo`, `internal`. Default `test`. Set to `pilot` only by a platform admin; that change emits `restaurant.kind_changed`. Every report filters on `kind = 'pilot'`.
- Internal users are always `actor_kind = internal`, so team actions never count as restaurant self-service.

### 4.4 Onboarding and access (thin release)

| Event | Class | Key payload fields | Feeds (doc 08) |
|---|---|---|---|
| `restaurant.created` | A | `slug`, `kind` | ON-3 start |
| `restaurant.kind_changed` | A | `from`, `to` | hygiene |
| `restaurant.status_changed` | A | `from`, `to`, `reason` | lifecycle |
| `restaurant.slug_changed` | A | `from`, `to` | QR-3 |
| `profile.updated` | A | `fields_changed[]` | onboarding progress |
| `branding.updated` | A | `fields_changed[]` | |
| `template.changed` | A | `from_key`, `to_key` | QR-3 |
| `user.invited` | A | `invited_role`, `expires_at`, `invitation_id` | ON-1 |
| `user.invitation_accepted` | A | `invitation_id`, `seconds_since_invite` | ON-1, RV-2 |
| `user.invitation_expired` | A (system) | `invitation_id` | ON-1 friction |
| `membership.role_changed` | A | `from`, `to` | permissions |
| `membership.removed` | A | `membership_id` | OP-1 |
| `email.sent` | A (system) | `template`, `provider_message_id` | ON-2 |
| `auth.login_succeeded` | A (platform when internal) | `app`, `session_id_hash` | engagement |
| `auth.login_failed` | B | `reason` (`bad_password`, `unknown_user`, `throttled`, `disabled`), `email_hash` | security, ON-1 friction |
| `auth.password_reset_requested` | A/B | `email_hash` (B if unknown user) | ON-2 |
| `auth.password_reset_completed` | A | — | ON-2 |
| `auth.session_revoked` | A | `reason` | OP-1, BG-2 drill 8 |
| `internal.restaurant_accessed` | A | `reason` (optional) | audit of team access |

Offline onboarding milestones (first contact, menu source received, missing info received, QR printed, QR installed) go in the roster sheet with dates, because they do not happen in the system.

### 4.5 Menu creation and updates

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `category.created` / `category.updated` / `category.archived` | A | `fields_changed[]` | ME-3 |
| `category.reordered` | A | `moved_count` | |
| `item.created` | A | `category_id`, `price_type`, `created_via` (`manual`) | ME-3 |
| `item.live_updated` | A | `changes` (`{"price_paise":[14000,15000]}`, `{"availability":["available","unavailable"]}`), `change_kinds[]` | UP-3, UP-4, PB-6 |
| `item.archived` | A | — | |
| `revision.created` | A | `revision_no`, `based_on_revision_id`, `fields_present[]`, `provenance` | ME-4, ME-5 |
| `revision.saved` | A | `save_seq`, `fields_changed[]` (explicit saves only, no autosave noise) | ME-6 friction |
| `revision.state_changed` | A | `from`, `to`, `comment_present` | RV-3 |
| `revision.sensitive_verified` | A | `fields[]` (dietary, allergens, ingredients) | RV-1 |
| `edit.conflict_detected` | B | `target_type`, `target_id`, `expected_version`, `actual_version` | ME-1, UP-2 |
| `edit.validation_failed` | B | `target_type`, `field_errors[]` (field names and codes only, never the values) | ME-6 |

### 4.6 Owner review and approval

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `review_request.created` | A | `target_count`, `target_types{}` | RV-3 |
| `review_request.sent` | A | `target_count`, `notify_channel` (`email`) | RV-3 start |
| `review_request.viewed` | A | `first_view` (bool), `seconds_since_sent` | RV-3 breakdown (sent → seen → decided) |
| `review.decision_recorded` | A | `review_request_id`, `decision`, `channel`, `evidence_asset_id`, `seconds_since_sent` | RV-1, RV-3, RV-5 |
| `review_request.closed` | A | `state`, `approved_count`, `changes_requested_count`, `pending_count`, `duration_s` | RV-3, RV-4 |

Owner reminders sent over WhatsApp or phone are logged in the time log as `review_chasing` (RV-6).

### 4.7 Publishing and correctness

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `publication.requested` | A | `trigger`, `source_event_ids[]` | PB-6 lag start |
| `publication.created` | A | `version_no`, `trigger`, `snapshot_sha256`, `snapshot_bytes`, `item_count`, `public_item_count`, `build_ms`, `lag_ms` (first source change → committed) | PB-6, PB-7, PB-8 |
| `publication.skipped_no_change` | A | `snapshot_sha256` | noise check |
| `publication.failed` | B + persisted | `stage` (`build`, `validate`, `write`), `error_code`, `attempt` | PB-4, PB-7 |
| `publication.rolled_back` | A | `from_version`, `to_version` | PB-5 |
| `menu.unpublished` / `menu.republished` | A | `reason` | OP-1 |
| `probe.propagation_measured` | B + `ops_probe_runs` | `changed_at`, `visible_at`, `latency_ms`, `outcome` | PB-6 |
| `reconciliation.completed` | B + `ops_reconciliation_runs` | `restaurants_checked`, `checks_run`, `mismatch_count` | PB-1, PB-3, RV-1 |
| `reconciliation.mismatch_found` | B + `ops_reconciliation_runs` | `restaurant_id`, `check`, `detail` | PB-3 (alert) |

### 4.8 QR, public traffic and performance

| Measurement | Class | Fields | Feeds |
|---|---|---|---|
| `qr.created` / `qr.revoked` | A | `code` | QR-3 |
| `qr.downloaded` | A | `format` (`png`, `svg`) | whether owners got their QR |
| `public.qr_redirected` (API log) | B | `qr_code`, `restaurant_id`, `status`, `edge_pop` | QR-8 (authoritative QR count) |
| `public.host_not_found` (API log) | B | `host_label` (truncated), `status` | BG-2 drill 6, mistyped slugs |
| Menu loads per restaurant (CDN log rollup) | C | `day_ist`, `restaurant_id`, `menu_loads`, `qr_redirects`, `bot_requests_excluded`, `cache_hit_ratio`, `status_5xx`, `bytes`, `p50/p95 time_taken_ms` | QR-8, QR-9 |
| API latency and errors per route | B (EMF metric) | `route`, `status_class`, `duration_ms` | QR-9 |
| Lighthouse CI per build | CI → S3 | `git_sha`, `fixture`, `lcp_ms`, `tbt_ms`, `cls`, `js_bytes_gz`, `snapshot_bytes_gz`, `a11y_violations` | QR-4, QR-5 |
| Canary run | B (Synthetics) | `restaurant_id`, `status`, `duration_ms` | QR-6 |
| In-venue time-to-menu | D (sheet) | `restaurant_code`, `date`, `device_model`, `network`, `signal_bars`, `seconds_to_readable`, `scanner_app` | QR-7 |
| QR placement | D (sheet) | `placement_id`, `restaurant_code`, `location`, `print_size_cm`, `installed_at`, `scan_test_result`, `light_condition` | QR-2 |

Team test scans inflate QR counts. Every planned team scan is logged in the field-test sheet with its time, and the weekly report shows those scans separately.

### 4.9 Photography, media, AI and translations (useful later, not in the thin release)

Photography is not in the thin release (decision pending from doc 08 §8 item 3). If the team does any photography work during the pilot, it is recorded in a **photo log sheet**: `restaurant_code`, `item_ref`, `intake_path`, `received_at`, `edit_minutes`, `revision_rounds`, `approved_at`, `approval_channel`. When Stages 3–4 ship, these events are added:

`media.upload_requested`, `media.upload_validated`, `media.upload_rejected` (`reason`, `detected_type`, `bytes`, `megapixels`), `media.derivatives_generated` (`ms`, `formats[]`), `photography_job.state_changed`, `photo_task.state_changed`, `photo_version.created` (`version_no`, `integrity_checklist`), `import.created`, `import.extraction_completed` / `import.extraction_failed`, `import.row_reviewed`, `import.applied` (`rows_applied`), `ai_run.completed` (`provider`, `model`, `prompt_version`, `input_tokens`, `output_tokens`, `latency_ms`, `cost_estimate_paise`), `translation.state_changed` (`locale`, `from`, `to`), `translation.stale_marked`.

### 4.10 Operations and releases

| Event | Class | Key fields | Why |
|---|---|---|---|
| `release.deployed` | A (platform) | `git_sha`, `environment`, `migration_version`, `deployed_by` | Correlate metric changes and incidents with releases |
| `migration.applied` | A (platform) | `version`, `duration_ms` | |
| `job.failed` / `job.discarded` | B + metric | `kind`, `attempt`, `error_code`, `restaurant_id` | BG-3, PB-7 |
| `job.queue_depth` | B metric | `queue`, `depth`, `oldest_age_s` | worker stalls (BG-2 drill 4) |
| `data.exported` | A | `scope`, `requested_by` | export and DPDP requests |
| `db.break_glass_session` | E + RDS logs | GitHub issue with `engineer-intervention` label; RDS connection log | OP-1, OP-4 |

## 5. Sources and how each is configured

### 5.1 Application database (authoritative for Class A)

`audit_logs` gains the envelope columns (see the schema change in `05-database-design.md` §3.11). Two small internal ops tables hold history that must outlive CloudWatch metrics:

- `ops_probe_runs` (`id`, `ran_at`, `probe`, `restaurant_id`, `latency_ms`, `outcome`, `detail`)
- `ops_reconciliation_runs` (`id`, `ran_at`, `restaurant_id`, `check`, `outcome`, `detail`)
- `public_traffic_daily` (`restaurant_id`, `day_ist`, `menu_loads`, `qr_redirects`, `bot_requests_excluded`, `status_5xx`, `cache_hits`, `bytes`, `p50_ms`, `p95_ms`, `source_log_files`, `computed_at`)

`public_traffic_daily` holds aggregates only; it never contains IP addresses or user agents.

### 5.2 Structured logs → CloudWatch Logs

- Go `slog` JSON to stdout, collected by the ECS `awslogs` driver. Log groups: `/menuly/{env}/api`, `/menuly/{env}/worker`.
- Every line: `ts`, `level`, `msg`, `request_id`, `restaurant_id`, `user_id`, `route`, `status`, `duration_ms`, `app_version`, `env`.
- Never logged: passwords, session tokens, cookies, reset/invite links, request bodies, full user agents. IP addresses are logged only on authentication endpoints (security purpose).
- Retention: 180 days (see §9.3 for why).
- Metrics are emitted with CloudWatch **Embedded Metric Format** inside the same log lines. This adds no agent or service.

### 5.3 CI

Lighthouse CI and axe results are uploaded as a summary JSON per build to the private S3 bucket under `ci-metrics/{git_sha}/`. GitHub Actions artifacts expire, so S3 is the record of truth.

### 5.4 CDN and load balancer logs

- CloudFront standard logs for the public-menu distribution and ALB access logs, delivered to a dedicated `{env}-menuly-logs` bucket in `ap-south-1`. Block public access, versioning on, lifecycle delete at 180 days. Access is restricted to the platform-admin role, and every read is recorded by CloudTrail.
- The `/q/{code}` response carries `Cache-Control: no-store`, so every scan reaches the API and is logged (`public.qr_redirected`). This is the authoritative QR count. CloudFront logs are the cross-check.
- A nightly worker job (`analytics.cdn_rollup`, existing job framework) parses the previous IST day's log files and writes `public_traffic_daily`. It recomputes the last 3 days each run to absorb late log delivery. Known bot user agents are counted separately and excluded.

### 5.5 Synthetic checks

- **Uptime canary:** one CloudWatch Synthetics canary every 5 minutes. Each run loads `/q/{code}` and the menu snapshot for every pilot restaurant and checks the expected restaurant name. It runs outside the application, so it still works when the app is down.
- **Propagation probe:** worker job, hourly, on the production `test` restaurant. It changes a price, polls the public snapshot through CloudFront until the change is visible, records `latency_ms` in `ops_probe_runs`, then restores the price.
- **Reconciliation:** worker job, daily at 04:00 IST. It rebuilds each pilot restaurant's snapshot in memory and compares it with the current publication. It also checks that every governed field in the snapshot has an approval event, and that no hidden, archived or unapproved record is present.

### 5.6 Google Sheets (Class D)

One workbook, **"Menuly Pilot Records"**, owned by a company Google Workspace account (not a personal Gmail account). It is shared only with named team members and has these tabs:

| Tab | Columns | Validation |
|---|---|---|
| `roster` (restricted) | `restaurant_code`, `restaurant_id`, `name`, `segment`, `source_menu_items`, `first_contact_at`, `menu_source_received_at`, `go_live_at`, `owner_contact` | Codes unique; dates as dates |
| `time_log` | `entry_id`, `date_ist`, `team_member_code`, `restaurant_code`, `activity`, `minutes`, `notes` | Dropdowns for codes and activity (categories from doc 08 §3); minutes 1–600 |
| `support_log` | `ticket_id` (`SUP-0001`), `restaurant_code`, `reported_at_ist`, `reporter_role`, `channel`, `category`, `severity`, `summary`, `github_issue`, `first_response_at`, `resolved_at`, `team_minutes` | Dropdowns; `summary` must not contain phone numbers or customer details |
| `qr_placements` | see §4.8 | |
| `field_tests` | in-venue timings and team test scans (§4.8) | |
| `usability_sessions` | `session_id`, `restaurant_code`, `participant_role`, `task` (T1–T6), `result`, `seconds`, `hints`, `consent_recorded`, `notes` | `consent_recorded` must be `yes` |
| `interviews` | `restaurant_code`, `date`, `ease_prices`, `ease_review`, `ease_public_menu`, `stop_reasons`, `asked_team_for` | Ratings 1–5 |
| `photo_log` | only if photo work happens (§4.9) | |
| `scorecard` | weekly import (§6) | |

### 5.7 GitHub Issues (Class E)

- Labels: `severity/S1`–`S4`, `type/bug`, `type/incident`, `type/engineer-intervention`, `type/pilot-feedback`, `area/*` (onboarding, catalog, review, publishing, public-menu, qr, ops), `restaurant/R01`… for pilot codes.
- Issue templates: **Bug** (steps, expected/actual, release SHA, request ID, restaurant code); **Incident** (detection source, start/end in IST, restaurants affected, customer-visible impact, timeline, root cause, regression test, action items, CERT-In/DPDP reporting assessment); **Engineer intervention** (what was done, why the admin UI could not do it, follow-up issue); **Pilot feedback** (request, restaurant code, frequency; feedback is recorded, not built).
- No personal data in issues: use pilot codes and request IDs, never names or phone numbers.

## 6. Central pilot dashboard and weekly scorecard

### 6.1 Live operations dashboard (CloudWatch dashboard, no new service)

| Widget | Source |
|---|---|
| Public menu availability per restaurant (canary) | Synthetics |
| Public 5xx rate, cache hit ratio | CloudFront metrics |
| API request rate, p95 latency, 5xx by route group | EMF metrics |
| Propagation probe latency (last 48 h) | EMF metric from probe |
| Publications created / failed (hourly) | EMF metrics |
| Job queue depth and oldest job age; job failures | EMF metrics |
| Reconciliation mismatches (last run) | EMF metric |
| Login failures, throttles | EMF metrics |
| RDS CPU, connections, free storage, replica/backup status | RDS metrics |
| ECS task count, CPU, memory, restarts | ECS metrics |
| SES sends, bounces, complaints | SES metrics |
| Error-tracking issue count (link) | D-26 tool |

### 6.2 Report pack

SQL views in the database, one per scorecard block, each named after the doc 08 metric ID it serves, for example `pilot_v_on3_time_to_first_publication` and `pilot_v_up3_self_updates`. A weekly worker job (Monday 06:00 IST) runs the views for the previous IST week (Monday 00:00 to Sunday 23:59:59 IST) and writes CSV files to `s3://{env}-menuly-private/reports/pilot/{yyyy}-W{ww}/`. The same command can be run on demand: `menuly report pilot --week 2027-W03`. A named team member imports the CSVs into the `scorecard` tab. This takes about 10 minutes and is automated later (L3).

### 6.3 Weekly restaurant-level scorecard (one row per pilot restaurant per week)

| Block | Columns | Source |
|---|---|---|
| Identity | `week`, `restaurant_code`, `segment`, `status`, `days_since_created`, `live_since` | DB + roster |
| Onboarding | `first_publication_at`, `working_days_to_publish` (ON-3), `team_minutes_to_publish` (ON-4) | DB + time log |
| Menu | `items_public`, `items_with_description` (ME-5), `items_changes_requested_pct` (ME-4), `entry_minutes_per_item` (ME-3) | DB + time log |
| Review | `reviews_sent`, `reviews_closed`, `median_hours_sent_to_decision` (RV-3), `reviews_pending_gt_5d`, `in_app_decision_pct` (RV-5), `reminders` (RV-6) | DB + time log |
| Publishing | `publications_by_trigger`, `publication_failures` (PB-7), `reconciliation_mismatches` (PB-3), `rollbacks` | DB + ops tables |
| Updates | `live_updates_total`, `live_updates_by_restaurant_pct` (UP-3), `self_update_days` (UP-4), `mobile_update_pct` | DB |
| Public | `qr_redirects`, `menu_loads`, `team_test_scans`, `status_5xx`, `availability_pct` (QR-6), `p95_time_taken_ms` | ops tables + canary + field tests |
| Effort & support | `team_minutes_total` and by activity (OP-2, OP-5), `support_contacts` (OP-3), `engineer_interventions` (OP-4) | Sheets + GitHub |
| Quality | `open_S1`, `open_S2`, `new_S3_S4` (BG-1, BG-8), `incidents` | GitHub |
| Gate status | `M_criteria_status` (green/red per doc 08 M IDs), `notes` | computed + reviewer |

A **programme summary** row aggregates all restaurants (medians and counts) and adds platform-wide values: propagation p95, canary availability, Lighthouse trend, job failure rate.

## 7. Error tracking, alerts, incident history and audit trails

### 7.1 Error tracking (D-26)

| Option | Covers | Cost/complexity |
|---|---|---|
| **A. Sentry (or similar), recommended** | API, worker, both dashboards, public menu; stack traces with source maps; grouping; release tracking | One external vendor. Configure: no IP storage, PII scrubbing, no request bodies, release = git SHA. Data stored outside India: acceptable only after counsel review (§9) |
| B. CloudWatch only | Backend errors via logs + metric filters | No new vendor. Frontend errors would need a small reporting endpoint, which is extra code to maintain |

Public-menu errors are sent with no user identifiers, only release, route, browser family and error fingerprint.

### 7.2 Alerts (CloudWatch alarms → SNS → email to on-call and founder)

| Alarm | Condition | Severity |
|---|---|---|
| Public menu down | Canary fails 2 consecutive runs for any pilot restaurant | S1 |
| Public 5xx | > 2% of public requests for 10 min | S1 |
| Propagation slow | Probe latency > 60 s on 2 consecutive runs, or probe failed | S2 |
| Reconciliation mismatch | `mismatch_count > 0` | S1 until triaged |
| Publication failures | Any `publication.failed` with no later success for that restaurant within 15 min | S2 |
| Job backlog | Oldest job age > 10 min | S2 |
| API errors | API 5xx > 1% for 10 min | S2 |
| API latency | p95 > 1.5 s for 15 min | S3 |
| Login failure spike | > 50 failures in 10 min | Security review |
| RDS | CPU > 80% for 15 min, free storage < 20%, connections > 80% of max | S2 |
| Backups | Automated backup missing for > 26 h | S2 |
| Email | SES bounce rate > 5% or complaint rate > 0.1% | S3 |
| Canary itself | No canary data for 15 min | S2 (monitoring is blind) |

Every alarm is triggered once before go-live to prove delivery (doc 08 BG-3).

### 7.3 Incident history

Every S1/S2 event and every triggered S1/S2 alarm gets a GitHub `type/incident` issue, opened immediately and completed within 5 working days, using the template in §5.7. The incident's `request_id`s, `event_id`s and release SHA link the issue to logs and audit records. Incidents are never deleted.

### 7.4 Audit trails

| Trail | What it records | Integrity |
|---|---|---|
| `audit_logs` | All Class A domain events | Application roles have no `UPDATE`/`DELETE`; only the migrator owns the table |
| AWS CloudTrail | All AWS management actions (IAM, S3 policy, RDS, ECS) and S3 data events on the logs bucket | Trail to the logs bucket, log file validation on |
| RDS logs | `log_connections`, `log_disconnections`, DDL statements (`log_statement = 'ddl'`) exported to CloudWatch Logs | 180 days |
| Break-glass access | Any human database session requires a `type/engineer-intervention` issue opened before access, read-only role by default, write role only with founder approval recorded in the issue | Reviewed weekly against RDS connection logs |
| GitHub | Code, deploys (`release.deployed`), issue history | GitHub's own history |

## 8. Retention, backups, exportability and recovery

### 8.1 Retention schedule (proposal; legal confirmation required, D-31)

| Data | Retention | Basis |
|---|---|---|
| `audit_logs` (domain events) | At least 3 years | Accountability, approval evidence, product history |
| Workflow tables, publications (content publishes) | Life of the restaurant account, then per D-31 | Product data |
| `live_update` publications | 30 days except current (doc 05 §3.8) | Reproducible from events |
| `public_traffic_daily`, ops tables | Life of the pilot + 3 years (aggregates, no personal data) | Future decisions |
| CloudWatch application logs | 180 days | CERT-In directions (§9.3) |
| CDN and ALB access logs (contain IPs) | 180 days, then deleted | CERT-In; minimisation |
| RDS logs | 180 days | Same |
| CloudTrail | 1 year | Security |
| CloudWatch metrics | AWS default (up to 15 months at reduced resolution) | Trends; important series also in ops tables |
| CI metrics in S3 | Indefinite (tiny) | Performance history |
| Error tracker events | 90 days (vendor plan default) | Debugging |
| Google Sheets | Life of pilot + 3 years, then review | Pilot evidence |
| Usability session notes | Life of pilot + 3 years | No recordings kept beyond 90 days after the pilot ends |
| Sessions, tokens | Purge 30 days after expiry | Minimisation |

If counsel confirms that the DPDP Rules require some logs to be kept for at least one year (§9.2), the 180-day values above are raised to one year for those logs only.

### 8.2 Backups

| What | How | Retention |
|---|---|---|
| PostgreSQL | RDS automated backups with point-in-time recovery | 14 days |
| PostgreSQL | Manual snapshot before every production migration | 90 days |
| PostgreSQL | Monthly logical export (`pg_dump`, custom format, encrypted) to the private bucket: a portable copy that does not depend on RDS | 12 months |
| PostgreSQL | Final snapshot and logical export at pilot end | 3 years |
| S3 private and logs buckets | Versioning; deletes need the platform-admin role | Noncurrent versions 30 days |
| Google Sheets | Version history, plus a weekly `.xlsx` export to `s3://…/archive/sheets/` | Life of pilot + 3 years |
| GitHub Issues | Monthly export via `gh api` (issues, comments, labels) as JSON to `s3://…/archive/github/` | Life of pilot + 3 years |
| CloudWatch dashboards and alarm definitions | Defined in Terraform, so they are in the repo | Permanent |

### 8.3 Exportability

All pilot data can be exported without vendor tools:
- Weekly CSV report pack (§6.2).
- Full logical database export (monthly).
- Per-restaurant export by a documented SQL script (`scripts/export-restaurant.sql`): profile, menu, revisions, publications and audit events as JSON/CSV. This is an internal script, not a product feature, and each use emits `data.exported`.
- Sheets as `.xlsx`, GitHub as JSON.

### 8.4 Recovery and drills

| Drill | Before go-live | Repeat |
|---|---|---|
| Point-in-time restore to a new RDS instance; verify `audit_logs` continuity (no gaps in `id` sequence apart from known rollbacks) and run the isolation suite | Yes (doc 08 BG-2) | Quarterly |
| Restore one Sheets tab from version history and from the S3 export | Yes | Once |
| Restore a deleted S3 object from a noncurrent version | Yes | Once |
| Rebuild `public_traffic_daily` for a past week from raw CDN logs and compare with stored values | Yes | Monthly (also a data-quality check) |

## 9. Privacy and legal requirements in India

Counsel must confirm everything in this section before launch. No compliance claims are made until then.

### 9.1 Personal data inventory

| Data subject | Data | Where | Purpose |
|---|---|---|---|
| Restaurant owners and staff | Name, email, phone (optional), role, login times, device class, IP on auth events, actions in audit log | DB, logs, error tracker | Account, security, accountability, pilot measurement |
| Restaurant owners | Contact details, support conversations, interview answers, usability observations | Sheets (restricted tabs) | Support and pilot evaluation |
| Menuly team | Name, role, actions, time log entries | DB, Sheets | Operations and capacity measurement |
| Menu visitors (customers) | IP address and user agent in CDN/ALB access logs only; no identifiers, no cookies, no localStorage ID in the thin release | Logs bucket (180 days) | Security, reliability, aggregate traffic counts |

### 9.2 Digital Personal Data Protection Act, 2023 and DPDP Rules, 2025

The Act's obligations commence in phases under the Rules. Check which provisions are in force on the pilot launch date. Points that shape this plan:

1. **Notice and lawful basis.** Owners, staff and team members get a clear notice of what is recorded and why (including the audit log and the time log), with consent where required. Account data the owner provides for the service may fall under the Act's "legitimate uses"; counsel to confirm.
2. **Visitors.** IP addresses in access logs may be personal data. The privacy notice on the public menu (PRD FR-10.11) must describe this logging. Counsel to confirm the basis for processing it.
3. **Children.** The Act restricts tracking and behavioural monitoring of children. We cannot know a visitor's age. This is a key reason the thin release uses no persistent visitor identifiers, and why L1 needs a privacy review first.
4. **Purpose limitation and minimisation.** Traffic is reduced to aggregates nightly. Raw logs are kept only for security and legal retention, access-restricted, and never joined to individuals.
5. **Reasonable security safeguards.** Encryption at rest (RDS, S3) and in transit, access control, access logging (CloudTrail, RDS logs), backups. The Rules also include log-retention provisions (reported as at least one year for certain logs). Counsel to confirm whether these apply and reconcile them with the 180-day values in §8.1.
6. **Breach notification.** A personal data breach must be reported to the Data Protection Board and to affected individuals as the Rules prescribe (an initial intimation without delay and a detailed report within a set period, reported as 72 hours). The incident template includes this assessment.
7. **Erasure.** Delete personal data when its purpose ends, per the retention schedule, and handle access/correction/erasure requests from owners and staff (the per-restaurant export script supports access requests).
8. **Grievance contact.** Publish a contact for privacy requests in the privacy notice.
9. **Processors and transfers.** AWS (`ap-south-1`, Mumbai), Google Workspace, GitHub and the error-tracking vendor process personal data on our behalf. The Act allows transfers outside India except to countries the government restricts. Keep primary data in India; send vendors only what they need (pseudonymous codes in GitHub and Sheets, scrubbed error events).

### 9.3 CERT-In Directions (April 2022)

1. Specified cyber incidents must be reported to CERT-In **within 6 hours** of noticing them. The incident template includes this check.
2. ICT system logs must be kept for a **rolling 180 days within Indian jurisdiction**. That is why application, CDN, ALB and RDS logs are kept for 180 days in `ap-south-1`.
3. System clocks must be synchronised to an approved NTP source. AWS services use the Amazon Time Sync Service; counsel or a security adviser should confirm this is acceptable.

### 9.4 IT Act, 2000 and SPDI Rules, 2011

Until the DPDP provisions fully replace them, the SPDI Rules treat passwords as sensitive personal data. Passwords are stored only as Argon2id hashes, never logged and never exported.

### 9.5 Consent records for pilot research

- Usability sessions: written or recorded consent before the session (`consent_recorded = yes`). Screen recordings, if any, capture the phone screen only (no faces or voices unless separately agreed) and are deleted 90 days after the pilot ends.
- Team time log: team members are told what is recorded and why.

## 10. Infrastructure and storage cost (estimate)

Estimates assume 10 pilot restaurants, about 300 menu loads per restaurant per day, light dashboard use, and `ap-south-1` pricing as I understand it. **Verify with the AWS Pricing Calculator before committing.** These costs are in addition to the base application infrastructure (ECS, RDS, ALB, CloudFront delivery).

| Item | Volume assumption | Approx. monthly cost (USD) |
|---|---|---|
| CloudWatch Logs ingestion + 180-day storage | ~1–3 GB/month | 1–3 |
| CloudWatch custom metrics (EMF) | ~30 metrics, low cardinality (no per-request dimensions; per-restaurant dimensions only where listed) | ~9 |
| CloudWatch alarms | ~20 | ~2 |
| CloudWatch dashboard | 1 (first 3 are free) | 0–3 |
| CloudWatch Synthetics canary | 1 canary every 5 min ≈ 8,640 runs | ~10–12 |
| CloudFront standard logs (legacy logging to S3) + ALB logs in S3 | ~1–2 GB/month, 180-day lifecycle | < 1 |
| CloudTrail (one management trail) + S3 data events on logs bucket | Low | 1–3 |
| RDS extra storage for events, ops tables, publications | < 2 GB | < 1 |
| Manual snapshots and monthly logical exports | ~5–15 GB in S3/snapshots | 1–2 |
| SNS email | Few hundred messages | ~0 |
| Error tracking (D-26) | Low volume | 0 (free tier) to ~30 |
| Google Workspace, GitHub | Existing accounts assumed | 0 extra |
| **Total observability overhead** | | **about 25–65 per month** |

Cost risks to avoid: a 1-minute canary per restaurant (about 40 times the cost above), high-cardinality metric dimensions (such as one metric per item or per user), and logging request bodies.

## 11. Preventing missing, duplicate or inconsistent measurements

| Risk | Control |
|---|---|
| A state change without an event | Events are written in the same transaction as the change through one `audit.Record(tx, …)` helper. A test per state-transition function asserts exactly one event of the expected name. A CI check fails if a service method that writes a governed table does not call the helper |
| An event without a state change | Same transaction: a rollback removes both |
| Duplicate events (retries, double clicks) | `event_id` unique constraint; idempotency keys on mutating endpoints; a job retry that re-runs a transaction generates no duplicate because the first commit already happened |
| Unregistered or malformed events | Registry with a JSON schema per `event_name` + `event_version`; payload validated before insert; unknown names rejected in tests |
| Clock inconsistency | Database clock for Class A, server clock for Class B, both UTC. Client time is never used for metrics. A single SQL function converts to IST for reporting |
| Double counting in aggregates | Rollups recompute whole days from raw data (`DELETE` + `INSERT` for that day in one transaction), never increment counters. Reruns are idempotent |
| Late or missing CDN logs | Nightly rollup recomputes the last 3 days; QR counts come from API logs (authoritative); a weekly check compares API QR counts with CDN QR counts and flags differences above 5% |
| Test, demo and team traffic in pilot metrics | `restaurants.kind` filter in every view; internal actors are separated; planned team test scans are logged and reported separately; the canary and probe use the `test` restaurant or a known user agent that is excluded |
| Bots inflating traffic | Known-bot user agents excluded and counted separately; the excluded count appears in the scorecard so the filter is visible |
| Metric definitions drifting | Each view is named after its doc 08 metric ID; definitions change only by a reviewed change to the view and doc 08, with a version note in the scorecard |
| Manual records incomplete | Sheets dropdowns and ranges; weekly completeness check: every team member has time entries for every working day, every support ticket has `resolved_at` or an open reason, every go-live has QR placement rows |
| Sheets and DB disagree on identity | Only `restaurant_code` + `restaurant_id` from the roster are used; the report pack outputs both |
| Silent loss of logs | Alarm on missing canary data; daily check that the previous day's CDN log files exist; CloudWatch log group subscription errors alarm |
| Event gaps after restore | Restore drill checks `audit_logs` id continuity and that the latest publication matches the reconciliation result |

## 12. Decisions needed

1. **D-26:** error tracking. Choose Sentry (recommended) or CloudWatch only.
2. Confirm that the thin release collects **no** customer-side dish/category/language events (L1 stays in Stage 5). Choosing otherwise is a scope change.
3. Confirm the 180-day log retention, and ask counsel about one-year log retention under the DPDP Rules.
4. Name the owner of the weekly report import and of the Sheets completeness check.
5. Confirm that a company Google Workspace account (not a personal Gmail) will own the pilot workbook.
6. Arrange legal review of §9: the privacy notice, the basis for visitor logs, the breach procedure and the vendor list.
