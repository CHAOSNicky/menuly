# 09 — Pilot Observability & Data Collection Plan (Thin End-to-End Release)

**Status:** Overall approach **accepted by the founder on 2026-12-10** (D-70). The former open parts were decided in the final decision round (R5): error tracking (A / D-26: Sentry free plan only if verified, else CloudWatch only), unique visitors later (B / D-23: device-local first-visit flags after legal review), retention (C / D-49: 180 days / ≥ 3 years as working values, final values after counsel), Workspace (D / D-48: cheapest verified plan, 2–3 seats). Updated for R5 also with offer-window, automatic-pause and paid-lapse events. The implementation checklist (F) is §13. Updated the same day for the confirmed decisions (photography in the pilot, approval separate from publishing, fast updates, external approvals, internal 2FA, `menuly.co.in` hosts). Updated again on 2026-12-10 for the second founder response and corrections: translation, language-approver, emergency-purge, trial-expiry and D-22 events added; compute wording aligned to the D-24 EC2 direction; OpenTofu. Nothing in the checklist (F) is marked complete. **Updated 2026-12-11 for the phase-1 cost reductions (R19, D-91):** uptime canary every 15 minutes instead of 5; about 12 custom metrics (V1 inputs §2d) instead of 38, with the other measurements kept as structured log fields and ops-table rows; 12 alarms (§7.2) instead of 24; no custom CloudWatch dashboard in phase 1 (§6.1). **R20:** logs stay available for **180 days in `ap-south-1`** (§9.3): 30 days in CloudWatch Logs plus a daily export to S3 kept 180 days (§5.2; D-91 item 8). **R22 (D-92, cost target ₹6,000/month):** the Synthetics canary is replaced by a scheduled Lambda uptime check every 5 minutes (§5.5); 9 custom metrics (API p95 latency now from logs); alarms unchanged at 12. **R24 (documentation review):** references and retention corrected. **R25:** D-92 confirmed; alarm emails go to a dedicated alert address with high-priority push on the founder's phone (D-47, §7.2); Owner TOTP events, the daily price digest and the `churned` status added (§4).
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
| M3 | Structured JSON logs with request, restaurant, user and release identifiers; no secrets; 180-day retention (30 days in CloudWatch Logs, 180 days as daily exports in S3, D-91) | 5.2 |
| M4 | CloudWatch metrics (via Embedded Metric Format in logs; 9 custom metrics, D-92, which replaced about 12 in D-91), alarms, SNS email alerts; no custom dashboard in phase 1 (saved Logs Insights queries and the automatic service dashboards instead, D-91) | 6.1, 7 |
| M5 | Uptime check outside the application (scheduled Lambda every 5 min, all pilot restaurants; D-92), hourly propagation probe, daily reconciliation job | 5.5 |
| M6 | CloudFront and origin access logs (EC2 origin, D-24; no ALB initially) to S3 in `ap-south-1`; nightly rollup into Postgres; `/q/{code}` served uncached so the API logs every QR redirect | 5.4 |
| M7 | Error tracking for API, worker and dashboards: CloudWatch always; Sentry free plan only if D-26 checks pass | 7.1 |
| M8 | CloudTrail enabled; RDS connection logging; a break-glass procedure for direct database access | 7.4 |
| M9 | Google Sheets workbook on the company Workspace account (plan per D-48) with roster, time log, support log, QR placements, field tests, usability sessions, interviews; data validation | 5.6 |
| M10 | GitHub labels and issue templates (bug, incident, engineer intervention, pilot feedback) | 5.7 |
| M11 | Weekly report pack (SQL views + scheduled CSV export) and the scorecard sheet | 6 |
| M12 | Lighthouse CI results persisted beyond CI artifact expiry | 5.3 |
| M13 | Backups (PITR, pre-migration snapshots, monthly logical export), S3 versioning and one restore drill | 8 |
| M14 | Privacy baseline: data inventory, notices, consent for usability sessions, team notice for the time log, access control, incident and breach procedure | 9 |
| M15 | Data-quality checks: event registry tests, completeness checks, exclusion rules | 11 |

| # | Useful later (not before go-live) | Trigger |
|---|---|---|
| L1 | Customer-side events (dish, category, language views; unique visitors) and real-user performance (Web Vitals) | **Not collected in the first pilot (confirmed, D-23).** Later Phase 1 only, after legal review; unique visitors via device-local first-visit flags (decision B, doc 11, confirmed) |
| L2 | Per-message email delivery tracking (SES event destination) | If invitation or reset problems appear |
| L3 | Automated import of the weekly CSVs into Google Sheets (Sheets API) | If the manual import becomes a burden |
| L4 | Athena tables over CDN logs for ad-hoc queries | First ad-hoc question the rollup cannot answer |
| L5 | Distributed tracing (OpenTelemetry / X-Ray) | When latency causes cannot be found from logs |
| L6 | Cross-region backup copies to AWS Hyderabad (`ap-south-2`), which keeps data in India | Before scaling beyond the pilot |
| L7 | S3 Object Lock on the audit/log archive | Before scaling, or if counsel requires tamper-evidence |
| L8 | AI extraction and AI translation-draft events (§4.9) | When those later stages ship (D-25). Photography and translation workflow events are must-have (§4.9) |
| L9 | Alert routing to chat or a paging service | When on-call is formalised (until then: alarm emails with high-priority push on the founder's phone, D-47, §7.2) |
| L10 | Self-service data export for restaurants | Post-pilot product decision |

## 3. Event classes

| Class | What | Where written | Guarantee |
|---|---|---|---|
| **A — Domain events** | Committed business state changes (created, updated, approved, published) | `audit_logs` table, same DB transaction as the change | Exactly one event per committed change. No event if the change rolls back |
| **B — Operational events** | Things that did not change state or happened outside a transaction: failed logins, edit conflicts, failed publications, probes, job failures, requests | Structured logs → CloudWatch Logs; key ones also as CloudWatch metrics; selected ones also persisted to ops tables | At-least-once; complete within log retention |
| **C — Edge traffic** | Every public HTTP request seen by CloudFront and the origin | CDN and origin access logs in S3, then a nightly rollup into Postgres | Best effort: AWS delivers CloudFront standard logs on a best-effort basis, so treat counts as approximate and cross-check with Class B |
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
| `actor_kind` | text | yes | `internal`, `restaurant`, `system` |
| `actor_user_id` | uuid | if a user acted | |
| `actor_role` | text | if a user acted | Role **at the time of the action** (`owner`, `manager`, `staff`, `platform_owner`, `menuly_admin`, `photographer`, `support`; D-41, D-41a) |
| `source_app` | text | yes | `admin`, `restaurant`, `public`, `worker`, `cli` |
| `device_class` | text | if a user acted | `mobile`, `tablet`, `desktop` (derived from user agent; the raw user agent is not stored) |
| `request_id` | text | if from a request | Joins the event to its log lines |
| `correlation_id` | uuid | optional | Groups related events (a review request, a publication run, an import) |
| `target_type`, `target_id` | text, uuid | yes for entity events | |
| `channel` | text | for approvals | `in_app_save_and_approve`, `in_app_review`, `external_recorded`, `system` |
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
| `branding_revision.created` / `branding_revision.state_changed` | A | `revision_no`, `from`, `to`, `fields_changed[]` | governed branding (D-10) |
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
| `auth.totp_enrolled` | A (platform; tenant for an Owner) | `user_kind` (`internal`, `owner`) | D-09 coverage; Owner adoption of optional TOTP (D-36, R25) |
| `auth.totp_failed` | B | `user_id` | security |
| `auth.recovery_code_used` | A (platform) | `remaining_codes` | security |
| `auth.totp_reset` | A (platform) | `reset_by`, `verification_method` | recovery procedure audit |
| `auth.break_glass_used` | A (platform) + GitHub issue | `operator`, `reason` | D-50 |

Offline onboarding milestones (first contact, menu source received, missing info received, QR printed, QR installed) go in the roster sheet with dates, because they do not happen in the system.

### 4.5 Menu creation and updates

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `category.created` / `category.updated` / `category.archived` | A | `fields_changed[]` | ME-3 |
| `category.reordered` | A | `moved_count` | |
| `item.created` | A | `category_id`, `price_mode`, `created_via` (`manual`) | ME-3 |
| `item.prices_updated` | A | `before` and `after` lists of `{label, amount_paise}`, `price_mode` before/after, `in_published_baseline` (bool) | UP-3, UP-4, PB-6 |
| `item.availability_updated` | A | `from`, `to`, `unavailable_display`, `in_published_baseline` | UP-3, UP-4, PB-6 |
| `item.structure_updated` | A | `changes` (category, order, visibility; per D-44) | ME-3 |
| `restaurant.tax_display_changed` | A | `from`, `to` | D-14 |
| `item.archived` | A | — | |
| `revision.created` | A | `revision_no`, `based_on_revision_id`, `fields_present[]`, `provenance` | ME-4, ME-5 |
| `revision.saved` | A | `save_seq`, `fields_changed[]` (explicit saves only, no autosave noise) | ME-6 friction |
| `revision.state_changed` | A | `from`, `to`, `comment_present` | RV-3 |
| `revision.allergen_state_set` | A | `state` (`contains`, `none_confirmed`, `not_provided`), `codes_count` | RV-1, D-16 |
| `edit.conflict_detected` | B | `target_type`, `target_id`, `expected_version`, `actual_version` | ME-1, UP-2 |
| `edit.validation_failed` | B | `target_type`, `field_errors[]` (field names and codes only, never the values) | ME-6 |

### 4.6 Owner review and approval

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `review_request.created` | A | `target_count`, `target_types{}` | RV-3 |
| `review_request.sent` | A | `target_count`, `notify_channel` (`email`) | RV-3 start |
| `review_request.viewed` | A | `first_view` (bool), `seconds_since_sent` | RV-3 breakdown (sent → seen → decided) |
| `review.changes_requested` | A | `review_request_id`, `target_type`, `target_id`, `seconds_since_sent` | RV-3, ME-4, PH-6 |
| `approval.recorded` | A | `target_type`, `target_id`, `target_content_sha256`, `approver_user_id`, `approver_capacity`, `channel` (`in_app_save_and_approve`, `in_app_review`, `external_recorded`), `approved_at`, `recorded_by_user_id`, `evidence_asset_id`, `review_request_id`, `seconds_since_sent` | RV-1, RV-3, RV-5, RV-8 |
| `review_request.closed` | A | `state`, `approved_count`, `changes_requested_count`, `pending_count`, `duration_s` | RV-3, RV-4 |

Owner reminders sent over WhatsApp or phone are logged in the time log as `review_chasing` (RV-6).

### 4.7 Publishing and correctness

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `publication.preview_generated` | A | `diff_counts` (items added/removed/changed, photos, branding) | RV-8 |
| `publication.activated` | A | `publication_id`, `version_no`, `trigger` (`full_publish`, `rollback`), `published_by`, `items_in_baseline`, `diff_counts`, `oldest_included_approval_age_s` | RV-8, PB-8 |
| `public_snapshot.rendered` | A | `snapshot_no`, `publication_id`, `trigger` (`full_publish`, `fast_update`, `rollback`, `pause`, `resume`, `offer_window`), `snapshot_sha256`, `snapshot_bytes`, `public_item_count`, `build_ms`, `lag_ms` (first source change → live), `source_event_ids[]` | PB-6, PB-7, PB-8, PB-9 |
| `public_snapshot.skipped_no_change` | A | `snapshot_sha256` | noise check |
| `publication.failed` | B + persisted | `stage` (`build`, `validate`, `copy_images`, `render`, `write`), `error_code`, `attempt` | PB-4, PB-7 |
| `media.renditions_released` | A | `photo_version_ids[]`, `count` | PH-2 |
| `menu.paused` / `menu.resumed` | A | `reason` (`trial_expired`, `paid_lapse_grace_ended`, `internal`, `other`), `paused_by` (`system` for the automatic pause) | OP-1, D-04 |
| `trial.reminder_sent` | A (system) | `days_before_end`, `channel` (`email`) | D-04 |
| `trial.expired` | A (system) | `trial_ends_at`, `recovery_ends_at`; followed by `menu.paused` (automatic, D-04) | D-04 |
| `trial.recovery_period_ended` | A (system) | `recovery_ends_at`, `subscription_state`, `sessions_revoked`; restaurant dashboard access closed (D-04b, R25) | D-04 |
| `restaurant.churned` / `restaurant.reactivated` | A | `reason` (required for `churned`), `by_user_id` (Menuly Admin) | D-31 (R25) |
| `notify.price_digest_sent` | A (system) | `owner_user_id`, `changes_count`, `period_start`, `period_end` | D-41 (R25) |
| `subscription.recorded` | A | `state` (`active`, `grace`, `lapsed`, `cancelled`), `period_start`, `period_end`, `recorded_by` (manual record, D-39) | D-04, D-39 |
| `subscription.grace_started` / `subscription.grace_ended` | A (system) | `grace_ends_at`; `grace_ended` is followed by `menu.paused` | D-04 |
| `offer.window_changed` | A (system) | `item_id`, `change` (`started`, `expired`), `publication_id`; followed by `public_snapshot.rendered` (trigger `offer_window`) | D-20 |
| `cdn.invalidation_requested` / `cdn.invalidation_completed` | A | `invalidation_id`, `paths[]`, `reason`, `requested_by`, `duration_s` | D-46 (audited emergency purge) |
| `publication.photo_blocked` | A | `photo_version_id`, `missing` (`payment`, `usage_rights`) | D-22 publish gate |
| `trial.started` | A | `first_published_at`, `trial_days`, `trial_ends_at` | D-05 |
| `probe.propagation_measured` | B + `ops_probe_runs` | `changed_at`, `visible_at`, `latency_ms`, `outcome` | PB-6 |
| `reconciliation.completed` | B + `ops_reconciliation_runs` | `restaurants_checked`, `checks_run`, `mismatch_count`. Checks: `snapshot_matches_baseline_and_live_fields`, `fast_update_matches_baseline`, `governed_fields_approved`, `no_unpublished_content_public`, `published_images_match_baselines`, `photo_assets_retained`, `fallback_matches_current_snapshot` (D-86, design approved in D-90, not built), `offer_entry_valid` (every offer in the live snapshot refers to an existing price entry with a higher price; R24 **[R]**) | PB-1, PB-3, PB-9, PB-10, RV-1, PH-1, PH-2 |
| `public_snapshot.fallback_write_failed` | B (alarm) | `restaurant_id`, `snapshot_no`, `error_code`, `attempt`. Proposed with D-86: the S3 fallback copy of the public snapshot could not be written | D-86 |
| `reconciliation.mismatch_found` | B + `ops_reconciliation_runs` | `restaurant_id`, `check`, `detail` | PB-3 (alert) |

### 4.8 QR, public traffic and performance

| Measurement | Class | Fields | Feeds |
|---|---|---|---|
| `qr.created` / `qr.revoked` | A | `code` | QR-3 |
| `qr.downloaded` | A | `format` (`png`, `svg`) | whether owners got their QR |
| `public.qr_redirected` (API log for `menuly.co.in/q/{code}`) | B | `qr_code`, `restaurant_id`, `target_host`, `status`, `restaurant_status` | QR-8 (authoritative QR-open count, D-03) |
| `public.host_not_found` (API log) | B | `host_label` (truncated), `status` | BG-2 drill 6, mistyped slugs |
| Menu loads per restaurant (CDN log rollup) | C | `day_ist`, `restaurant_id`, `menu_loads`, `qr_redirects`, `bot_requests_excluded`, `cache_hit_ratio`, `status_5xx`, `bytes`, `p50/p95 time_taken_ms` | QR-8, QR-9 |
| API latency and errors per route | B (log fields `route`, `status`, `duration_ms`; API 5xx also as an EMF metric, D-92) | `route`, `status_class`, `duration_ms` | QR-9 |
| Lighthouse CI per build | CI → S3 | `git_sha`, `fixture`, `lcp_ms`, `tbt_ms`, `cls`, `js_bytes_gz`, `snapshot_bytes_gz`, `a11y_violations` | QR-4, QR-5 |
| Uptime check run | B (uptime Lambda logs and its metric, D-92) | `restaurant_id`, `status`, `duration_ms` | QR-6 |
| In-venue time-to-menu | D (sheet) | `restaurant_code`, `date`, `device_model`, `network`, `signal_bars`, `seconds_to_readable`, `scanner_app` | QR-7 |
| QR placement | D (sheet) | `placement_id`, `restaurant_code`, `location`, `print_size_cm`, `installed_at`, `scan_test_result`, `light_condition` | QR-2 |

Team test scans inflate QR counts. Every planned team scan is logged in the field-test sheet with its time, and the weekly report shows those scans separately.

### 4.9 Photography and media (must-have, D-66) and later-stage events

Photography is in the thin release. Must-have events:

| Event | Class | Key payload fields | Feeds |
|---|---|---|---|
| `photography_job.created` / `photography_job.state_changed` | A | `intake` (`restaurant_supplied`, `on_site`), `from`, `to`, `scheduled_start`, `assigned_to` | PH-7, PH-9 |
| `media.upload_requested` | A | `purpose`, `declared_bytes` | PH-4 |
| `media.upload_validated` | A | `asset_id`, `detected_type`, `bytes`, `width`, `height`, `megapixels`, `sha256_prefix` | PH-1 |
| `media.upload_rejected` | B | `reason`, `detected_type`, `bytes`, `megapixels` | PH-4 |
| `photo_task.state_changed` | A | `item_id`, `from`, `to` | PH-7 |
| `photo_version.created` | A | `version_no`, `source_asset_id`, `edited_asset_id` | PH-5, PH-6 |
| `photo_version.integrity_checklist_completed` | A | `checklist` (all booleans) | PH-3 |
| `media.renditions_generated` | A | `asset_id`, `formats[]`, `widths[]`, `ms` | performance |
| `service_record.updated` | A | `kind`, `payment_state`, `usage_rights_status`, `agreement_signed` (bool) | D-22 |
| `founder_exception.recorded` | A | `exception_id`, `rule` (`photo_payment`, `photo_usage_rights`), `approved_by`, `recorded_by` | D-22 |
| `restaurant.language_approver_changed` | A | `locale`, `from`, `to` (`owner`, `menuly_team`) | D-51 |
| `translation.created` / `translation.state_changed` | A | `locale`, `subject_type`, `origin` (`human`; `ai_draft` later), `from`, `to` | D-17, D-51, D-64 |
| `translation.marked_outdated` | A (system) | `locale`, `subject_type`, `source_revision_id` | D-17 |

Approvals of photo versions use `approval.recorded` (§4.6); public release uses `media.renditions_released` (§4.7). Team editing and shoot time come from the time log (`photo_editing`, `photo_shoot`, `photo_travel`).

Later stages add: `import.created`, `import.extraction_completed` / `import.extraction_failed`, `import.row_reviewed`, `import.applied`, `ai_run.completed` (`provider`, `model`, `prompt_version`, `input_tokens`, `output_tokens`, `latency_ms`, `cost_estimate_paise`), `translation.state_changed` (`locale`, `from`, `to`) (translation workflow events themselves are must-have above; this list adds only the AI-run fields).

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

- Go `slog` JSON to stdout, collected by the container `awslogs` log driver on the EC2 instance (D-24 direction). Log groups: `/menuly/{env}/api`, `/menuly/{env}/worker`.
- Every line: `ts`, `level`, `msg`, `request_id`, `restaurant_id`, `user_id`, `route`, `status`, `duration_ms`, `app_version`, `env`.
- Never logged: passwords, session tokens, cookies, reset/invite links, request bodies, full user agents. IP addresses are logged only on authentication endpoints (security purpose).
- Retention: **180 days in `ap-south-1`** (see §9.3 for why), kept in two places (D-91 item 8, R20): **30 days in CloudWatch Logs** for queries, and a **daily export** of every log group (application, RDS, Session Manager) to the environment's logs bucket under `cloudwatch/{log-group}/{yyyy-mm-dd}/`, with a **180-day lifecycle**. The export is one `CreateExportTask` per log group for the previous IST day, started by EventBridge Scheduler through a small Lambda function that waits for each task to finish (CloudWatch Logs runs one export task per account at a time). A failed or missing export sends an SNS email (Lambda failure destination) and is caught by the daily log-file check (§11); a missed day is re-exported while it is still inside the 30 days. Logs older than 30 days are read from S3 (gzip files) during an investigation.
- Metrics are emitted with CloudWatch **Embedded Metric Format** inside the same log lines. This adds no agent or service.

### 5.3 CI

Lighthouse CI and axe results are uploaded as a summary JSON per build to the private S3 bucket under `ci-metrics/{git_sha}/`. GitHub Actions artifacts expire, so S3 is the record of truth.

### 5.4 CDN and load balancer logs

- CloudFront standard logs for the public-menu and apex distributions and origin access logs from the EC2 origin (D-24 direction), delivered to a dedicated `{env}-menuly-logs` bucket in `ap-south-1` under the prefixes `cloudfront/` and `origin/`. Block public access, versioning on. Lifecycle rules are per prefix **[R]**: `cloudfront/` and `origin/` are deleted (current and noncurrent versions) at 180 days; CloudTrail's files under `cloudtrail/` are kept 1 year (§8.1), so one bucket-wide 180-day rule would delete them too early. Access is restricted to the platform-admin role (and the worker role for `analytics.cdn_rollup`). Every `GetObject` on `cloudfront/` and `origin/` is recorded by CloudTrail, because these logs contain visitor IP addresses (D-89).
- The `/q/{code}` response carries `Cache-Control: no-store`, so every scan reaches the API and is logged (`public.qr_redirected`). This is the authoritative QR count. CloudFront logs are the cross-check.
- A nightly worker job (`analytics.cdn_rollup`, existing job framework) parses the previous IST day's log files and writes `public_traffic_daily`. It recomputes the last 3 days each run to absorb late log delivery. Known bot user agents are counted separately and excluded.

### 5.5 Synthetic checks

- **Uptime check (D-92, R22; replaces the Synthetics canary of D-91):** a small Lambda function (Go, 256 MB) started by EventBridge Scheduler **every 5 minutes**. Each run requests `/q/{code}` and the menu snapshot for every pilot restaurant through CloudFront, checks the redirect target and the expected restaurant name, retries a failed request once after 10 s, logs one line per restaurant (`restaurant_id`, `status`, `duration_ms`) and publishes one custom metric: the number of failing restaurants in the run. It uses a known user agent excluded from pilot traffic (F9). It runs outside the application (Lambda, not the instance), so it still works when the app is down. It does not render the page in a browser; Lighthouse CI covers rendering (QR-4).
- **Propagation probe:** worker job, hourly, on the production `test` restaurant. It changes a price, polls the public snapshot through CloudFront until the change is visible, records `latency_ms` in `ops_probe_runs`, then restores the price.
- **Reconciliation:** worker job, daily at 04:00 IST. It rebuilds each pilot restaurant's snapshot in memory and compares it with the current publication. It also checks that every governed field in the snapshot has an approval event, and that no hidden, archived or unapproved record is present.

### 5.6 Google Sheets (Class D)

One workbook, **"Menuly Pilot Records"**, owned by the company-managed Google Workspace account on `menuly.co.in` (confirmed, D-72; plan per D-48). Maintained by the **Pilot Operations Owner** (D-69). It holds reports, scorecards and operational logs only: menu data stays in PostgreSQL, photos in S3, application logs in AWS, backups in AWS. It is shared only with named team members and has these tabs:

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

### 6.1 Live operations view (phase 1: no custom dashboard, D-91)

Phase 1 has **no custom CloudWatch dashboard** (D-91, R19; a dashboard costs about 3 USD/month and is a phase 2 item). The same views come from free or already-paid sources: CloudWatch's automatic service dashboards (default metrics), the uptime check's log group, and **saved Logs Insights queries** defined in OpenTofu (queries are billed only by the data they scan).

| View | Phase 1 source |
|---|---|
| Public menu availability per restaurant (uptime check) | Uptime metric and a saved Logs Insights query on the uptime check's log lines |
| Public 5xx rate, cache hit ratio | CloudFront console reports (default metrics) |
| API request rate, p95 latency, 5xx | API 5xx metric (no route-group dimension); p95 latency and all values by route group: saved Logs Insights query on `route`, `status`, `duration_ms` (D-92) |
| Propagation probe latency (last 48 h) | `ops_probe_runs` and a saved Logs Insights query |
| Publications created / failed; reconciliation mismatches | Saved Logs Insights queries and ops tables; failures also raise the menu-consistency alarm (§7.2) |
| Job queue depth and oldest job age; job failures | Oldest-job-age metric; queue depth and failures by saved Logs Insights query |
| Login failures, throttles | Saved Logs Insights query |
| RDS CPU, connections, free storage, backup status | Automatic RDS dashboard (default metrics); backup events by RDS event notification (§7.2) |
| Compute health: instance status checks, CPU and CPU credit balance, memory, disk, container restarts | Automatic EC2 dashboard; memory and disk metrics from the CloudWatch agent |
| SES sends, bounces, complaints | SES console (default reputation metrics) |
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
| Public | `qr_redirects`, `menu_loads`, `team_test_scans`, `status_5xx`, `availability_pct` (QR-6), `p95_time_taken_ms` | ops tables + uptime check + field tests |
| Effort & support | `team_minutes_total` and by activity (OP-2, OP-5), `support_contacts` (OP-3), `engineer_interventions` (OP-4) | Sheets + GitHub |
| Quality | `open_S1`, `open_S2`, `new_S3_S4` (BG-1, BG-8), `incidents` | GitHub |
| Gate status | `M_criteria_status` (green/red per doc 08 M IDs), `notes` | computed + reviewer |

A **programme summary** row aggregates all restaurants (medians and counts) and adds platform-wide values: propagation p95, uptime-check availability, Lighthouse trend, job failure rate.

## 7. Error tracking, alerts, incident history and audit trails

### 7.1 Error tracking (D-26, confirmed in R5 — conditional on verification, doc 11 §A)

- **CloudWatch** is always the primary source for backend errors and all alarms.
- **Sentry free Developer plan** is added for stack traces, grouping and frontend errors **only if** its quota, terms and privacy settings are verified (doc 11 §A). No paid plan without founder approval.
- If Sentry is not used: dashboards and the public menu send errors to a small `/api/client-errors` endpoint that writes structured logs (rate-limited, no identifiers).
- Public-menu errors never carry user identifiers: only release, route, browser family and error fingerprint.

### 7.2 Alerts (CloudWatch alarms → SNS → email to the primary support contact and the founder)

During support hours (Monday–Saturday, 9 AM–9 PM IST) the primary support contact acknowledges and escalates S1 alerts immediately to the founder (technical escalation owner, D-67). Outside support hours S1 alerts go to the founder by phone (D-47, confirmed); the path is tested before launch. Alarms are sent by email (SNS, D-91) to a dedicated alert address; the founder's phone gives that address high-priority push notifications that sound out of hours (D-47, R25; no added cost). Email delivery is not guaranteed, so the path is tested before launch (F35b) and after any phone or mail-app change.


| # | Alarm | Condition | Severity |
|---|---|---|---|
| 1 | Public menu down | Uptime check reports a failing restaurant (after its one retry) on 2 consecutive runs, **or no uptime data for 15 min** (missing data treated as failing; covers a stopped checker) | S1 |
| 2 | API errors | API 5xx > 1% for 10 min (covers the public menu API, QR redirects and dashboards; replaces the separate "public 5xx" alarm, whose origin errors it includes) | S1 |
| 3 | Menu consistency | Any of: `publication.failed` with no later success for that restaurant within 15 min; propagation probe latency > 60 s on 2 consecutive runs or probe failed; reconciliation `mismatch_count > 0`. One metric; the logs say which | S1 until triaged |
| 4 | Job backlog | Oldest job age > 10 min | S2 |
| 5 | RDS CPU | CPU > 80% for 15 min | S2 |
| 6 | RDS storage | Free storage < 20% | S2 |
| 7 | Origin certificate expiry | Days to expiry below threshold (origin-resilience design §2.3) | S2 |
| 8 | Origin certificate rotation | Rotation function failed (design §2.3) | S2 |
| 9 | Menu fallback write | Fallback copy write failed (design §5.3) | S2 |
| 10 | Replacement stuck | Auto Scaling group capacity above 1 for 30 min (design §3.8.4) | S2 |
| 11 | Replacement interrupted | Run record older than 60 min (design §3.8.4) | S2 |
| 12 | Root disk | Root file system above 75% (design §3.3) | S2 |

**Moved out of CloudWatch alarms in phase 1 (D-91):**

| Former alarm | Phase 1 handling |
|---|---|
| API latency (p95 > 1.5 s) | No metric and no alarm (D-92): p95 from logs by saved Logs Insights query, reviewed weekly; measured in V3 |
| Login failure spike | Structured logs and a saved Logs Insights query; in-app throttling unchanged |
| RDS connections > 80% of max | No alarm: the API and worker connection pools are sized well below `max_connections` of `db.t4g.micro` (checked in V3) |
| Backups missing | **RDS event notification** (backup category) to the same SNS topic: an alert without a CloudWatch alarm (verify that RDS event subscriptions carry no charge) |
| SES bounce and complaint rates | SES default reputation metrics and AWS account notifications; checked weekly |
| Surplus CPU credit charges | AWS Budgets alerts (D-78) |
| Log subscription errors | Not applicable while no subscription filter exists; added with an alarm if one is introduced |

Every alarm is triggered once before go-live to prove delivery (doc 08 BG-3).

### 7.3 Incident history

Every S1/S2 event and every triggered S1/S2 alarm gets a GitHub `type/incident` issue, opened immediately and completed within 5 working days, using the template in §5.7. The incident's `request_id`s, `event_id`s and release SHA link the issue to logs and audit records. Incidents are never deleted.

### 7.4 Audit trails

| Trail | What it records | Integrity |
|---|---|---|
| `audit_logs` | All Class A domain events | Application roles have no `UPDATE`/`DELETE`; only the migrator owns the table |
| AWS CloudTrail | All AWS management actions (IAM, S3 policy, RDS, compute). S3 data events: read-only `GetObject` on the logs bucket prefixes `cloudfront/`, `origin/` and `cloudwatch/` only (D-89; `cloudwatch/` added R21), so log deliveries, exports, the trail's own files and every other bucket create no data events | Trail to the logs bucket under `cloudtrail/` (kept 1 year), log file validation on |
| RDS logs | `log_connections`, `log_disconnections`, DDL statements (`log_statement = 'ddl'`) exported to CloudWatch Logs | 180 days (30 in CloudWatch Logs, then S3 exports, §5.2) |
| Break-glass access | Any human database session requires a `type/engineer-intervention` issue opened before access, read-only role by default, write role only with founder approval recorded in the issue | Reviewed weekly against RDS connection logs |
| GitHub | Code, deploys (`release.deployed`), issue history | GitHub's own history |

## 8. Retention, backups, exportability and recovery

### 8.1 Retention schedule (proposal; legal confirmation required, D-31)

| Data | Retention | Basis |
|---|---|---|
| `audit_logs` (domain events) | At least 3 years | Accountability, approval evidence, product history |
| Workflow tables, publications (content publishes) | Life of the restaurant account, then per D-31 | Product data |
| `fast_update` and `offer_window` snapshots | 90 days except current (doc 05 §3.8) | Reproducible from their baseline and the audit log |
| `public_traffic_daily`, ops tables | Life of the pilot + 3 years (aggregates, no personal data) | Future decisions |
| CloudWatch application logs | 30 days in CloudWatch Logs + 180 days as daily S3 exports (D-91) | CERT-In directions (§9.3) |
| CDN and origin access logs (contain IPs) | 180 days, then deleted | CERT-In; minimisation |
| RDS logs | 30 days in CloudWatch Logs + 180 days as daily S3 exports (D-91) | Same |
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
| CloudWatch alarm definitions and saved queries | Defined in OpenTofu (D-24), so they are in the repo | Permanent |

### 8.3 Exportability

All pilot data can be exported without vendor tools:
- Weekly CSV report pack (§6.2).
- Full logical database export (monthly).
- Per-restaurant export by a documented SQL script (`scripts/export-restaurant.sql`): profile, menu, revisions, publications and audit events as JSON/CSV. This is an internal script, not a product feature, and each use emits `data.exported`.
- Sheets as `.xlsx`, GitHub as JSON.

### 8.4 Recovery and drills

| Drill | Before go-live | Repeat |
|---|---|---|
| Point-in-time restore to a new database instance; **measure actual RPO** (newest per-minute marker row recovered vs the chosen failure point) and **actual RTO** (incident declared → application serving verified data); verify `audit_logs` continuity and run the isolation suite. Targets per D-27 once confirmed | Yes (doc 08 BG-2) | Quarterly |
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
| Menu visitors (customers) | IP address and user agent in CDN and origin access logs only; no identifiers, no cookies, no localStorage ID in the thin release | Logs bucket (180 days) | Security, reliability, aggregate traffic counts |

### 9.2 Digital Personal Data Protection Act, 2023 and DPDP Rules, 2025

The Act's obligations commence in phases under the Rules. Check which provisions are in force on the pilot launch date. Points that shape this plan:

1. **Notice and lawful basis.** Owners, staff and team members get a clear notice of what is recorded and why (including the audit log and the time log), with consent where required. Account data the owner provides for the service may fall under the Act's "legitimate uses"; counsel to confirm.
2. **Visitors.** IP addresses in access logs may be personal data. The privacy notice on the public menu (PRD FR-10.7) must describe this logging. Counsel to confirm the basis for processing it.
3. **Children.** The Act restricts tracking and behavioural monitoring of children. We cannot know a visitor's age. This is a key reason the thin release uses no persistent visitor identifiers, and why L1 needs a privacy review first.
4. **Purpose limitation and minimisation.** Traffic is reduced to aggregates nightly. Raw logs are kept only for security and legal retention, access-restricted, and never joined to individuals.
5. **Reasonable security safeguards.** Encryption at rest (RDS, S3) and in transit, access control, access logging (CloudTrail, RDS logs), backups. The Rules also include log-retention provisions (reported as at least one year for certain logs). Counsel to confirm whether these apply and reconcile them with the 180-day values in §8.1.
6. **Breach notification.** A personal data breach must be reported to the Data Protection Board and to affected individuals as the Rules prescribe (an initial intimation without delay and a detailed report within a set period, reported as 72 hours). The incident template includes this assessment.
7. **Erasure.** Delete personal data when its purpose ends, per the retention schedule, and handle access/correction/erasure requests from owners and staff (the per-restaurant export script supports access requests).
8. **Grievance contact.** Publish a contact for privacy requests in the privacy notice.
9. **Processors and transfers.** AWS (`ap-south-1`, Mumbai), Google Workspace, GitHub and the error-tracking vendor process personal data on our behalf. The Act allows transfers outside India except to countries the government restricts. Keep primary data in India; send vendors only what they need (pseudonymous codes in GitHub and Sheets, scrubbed error events).

### 9.3 CERT-In Directions (April 2022)

1. Specified cyber incidents must be reported to CERT-In **within 6 hours** of noticing them. The incident template includes this check.
2. ICT system logs must be kept for a **rolling 180 days within Indian jurisdiction**. That is why application, CDN, origin and database logs are kept for 180 days in `ap-south-1`.
3. System clocks must be synchronised to an approved NTP source. AWS services use the Amazon Time Sync Service; counsel or a security adviser should confirm this is acceptable.

### 9.4 IT Act, 2000 and SPDI Rules, 2011

Until the DPDP provisions fully replace them, the SPDI Rules treat passwords as sensitive personal data. Passwords are stored only as Argon2id hashes, never logged and never exported.

### 9.5 Consent records for pilot research

- Usability sessions: written or recorded consent before the session (`consent_recorded = yes`). Screen recordings, if any, capture the phone screen only (no faces or voices unless separately agreed) and are deleted 90 days after the pilot ends.
- Team time log: team members are told what is recorded and why.

## 10. Observability cost estimate (expected pilot usage)

Assumptions: 10 pilot restaurants, ~300 menu loads per restaurant per day, light dashboard use, `ap-south-1`. Figures are estimates; **verify in the AWS Pricing Calculator.** Base infrastructure (compute, database, load balancer if any, CloudFront delivery) is costed in [`10-aws-infrastructure-options.md`](10-aws-infrastructure-options.md).

| Item | Volume assumption | Approx. monthly (USD) |
|---|---|---|
| CloudWatch Logs ingestion + 30-day storage, daily exports kept 180 days in S3 (D-91) | ~1–3 GB/month | 1–3 |
| CloudWatch custom metrics (EMF, CloudWatch agent, the uptime metric) | 9 metrics (D-92), low cardinality (inventory in `prep/v1-pricing-calculator-inputs.md` §2d) | ~2.7 |
| CloudWatch alarms | 12 (§7.2, D-91) | ~1.2 |
| CloudWatch dashboard | None in phase 1 (D-91) | 0 |
| Uptime check (D-92) | Lambda every 5 min (8,640 runs, 256 MB, ~5 s) started by EventBridge Scheduler, checking all pilot restaurants | ~0.2 (Lambda and scheduler); its metric is in the custom-metrics row and its logs in the CloudWatch Logs row |
| CloudFront and load-balancer/origin access logs in S3 | ~1–2 GB/month, 180-day lifecycle | < 1 |
| CloudTrail (first management trail; `GetObject` data events on `cloudfront/`, `origin/` and `cloudwatch/`, D-89) | Management events: no charge; data events ~50,000/month (both environments) | 1–3 (storage of trail files and data events) |
| Database storage for events, ops tables, snapshots | < 2 GB, inside the 20 GB RDS storage already priced in doc 10 §0 | 0 extra |
| Pre-migration snapshots (RDS backup storage, V1 P3) and monthly portable exports (S3, V1 P5) | ~5–15 GB | 1–2 |
| SNS email | Few hundred messages | ~0 |
| Sentry Developer plan (if D-26 checks pass) | Expected 200–3,000 errors/month with public-menu sampling | **0** (no paid plan without approval) |
| Google Workspace (D-48) | 2–3 seats on the lowest suitable plan | Reported ₹99–270 per seat per month + GST, to verify (doc 11 §D); outside AWS |
| GitHub | Existing account | 0 extra (CI minutes: doc 10 §7) |
| **AWS observability total** | | **about 7–10 per month** (about 15–20 after D-91 and about 24–35 before it; V1 figures in `prep/v1-calculator-results.md`) |

Cost risks to avoid: a browser-based Synthetics canary (about 5–19 USD/month in the earlier estimates), high-cardinality metric dimensions (one metric per item or per user), and logging request bodies.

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
| Test, demo and team traffic in pilot metrics | `restaurants.kind` filter in every view; internal actors are separated; planned team test scans are logged and reported separately; the uptime check and probe use the `test` restaurant or a known user agent that is excluded |
| Bots inflating traffic | Known-bot user agents excluded and counted separately; the excluded count appears in the scorecard so the filter is visible |
| Metric definitions drifting | Each view is named after its doc 08 metric ID; definitions change only by a reviewed change to the view and doc 08, with a version note in the scorecard |
| Manual records incomplete | Sheets dropdowns and ranges; weekly completeness check: every team member has time entries for every working day, every support ticket has `resolved_at` or an open reason, every go-live has QR placement rows |
| Sheets and DB disagree on identity | Only `restaurant_code` + `restaurant_id` from the roster are used; the report pack outputs both |
| Silent loss of logs | The public-menu-down alarm treats missing uptime data as failing; daily check that the previous day's CDN log files **and CloudWatch Logs exports** exist; the export function emails on failure (§5.2); a log-subscription-errors alarm only if a subscription filter is introduced (none in phase 1) |
| Event gaps after restore | Restore drill checks `audit_logs` id continuity and that the latest publication matches the reconciliation result |

## 12. Decision status

| Item | Status |
|---|---|
| Overall approach, sources of truth, envelope fields, data separation, dashboard + scorecards, alert testing, incident records, audit trails, controlled DB access, backups and drills, `stale-if-error`, reproducible reports | **Confirmed** (D-70) |
| First pilot collects only restaurant-level QR opens and menu visits | **Confirmed** (D-23) |
| Pilot Operations Owner runs weekly reporting and completeness checks | **Confirmed** (D-69) |
| Company-managed Google account owns the workbook | **Confirmed** (D-72); plan: cheapest verified plan with 2–3 seats, **confirmed** (D-48), price to verify before purchase |
| Error tracking: Sentry free plan if its terms, quota and data location are verified, else CloudWatch only | **Confirmed** (D-26); verification pending |
| Unique visitors in later stages: device-local first-visit flags, only after legal review | **Confirmed** (D-23 B); legal review is a gate |
| Log retention 180 days (30 in CloudWatch Logs + S3 exports, D-91); audit/approvals ≥ 3 years | **Confirmed as working values** (D-49); final values after counsel |
| Legal review of §9 | **Launch prerequisite**, arranged by the founder (D-71) |
| Out-of-hours emergency contact for S1 alerts: the founder by phone, tested before launch | **Confirmed** (D-47) |
| CloudWatch monitoring and alerting, incident procedures, cost tags, monthly cost review, AWS Budgets | **Confirmed** (D-78) |
| Language usage and dish-detail browsing answered through interviews only; no such analytics in the first pilot | **Confirmed** (D-23) |
| Targeted, audited emergency purge; 24 h stale window | **Confirmed** (D-46) |
| Phase-1 cost reductions: 12 alarms, no custom dashboard (D-91); about 12 custom metrics and the canary every 15 min (D-91, both superseded by D-92) | **Confirmed** (D-91, R19) |
| Cost target ₹6,000/month: Lambda uptime check every 5 min, 9 custom metrics | **Confirmed** (D-92, R22; confirmed R25) |
| CloudWatch Logs 30 days plus daily S3 exports kept 180 days (D-91 item 8) | **Confirmed** (R20) |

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
| F7 | `restaurants.kind` with default `test`; only platform admins set `pilot` | Permission test; event `restaurant.kind_changed` |
| F8 | All report views filter `kind = 'pilot'` and separate internal actors | Report test with mixed fixture data returns only pilot rows |
| F9 | Uptime check and probe use the `test` restaurant or an excluded user agent | Weekly report shows zero uptime-check traffic in pilot rows |
| F10 | Team test scans logged in `field_tests` | Scorecard shows `team_test_scans` column |

### 13.3 Logs, metrics, alerts, saved queries
| # | Task | Verify |
|---|---|---|
| F11 | Structured JSON logs with redaction; 30-day retention on all log groups; daily export to `cloudwatch/` in the logs bucket with a 180-day lifecycle (§5.2) | Log sample review: no tokens, cookies, bodies; retention and lifecycle settings checked; one day's export restored and read; a forced export failure sends the email |
| F12 | EMF metrics per the V1 §2d inventory (9 custom metrics in total, D-92); all other measurements (requests by route group, publications, jobs, probe, reconciliation, logins) as structured log fields | Metrics visible in CloudWatch; no other metric names published (check the metric count against §2d) |
| F13 | All alarms in §7.2 created | **Each alarm triggered once**; email received by support contact and founder |
| F14 | Saved Logs Insights queries for the §6.1 views, defined in OpenTofu (no custom dashboard in phase 1, D-91) | Each query run once; results screenshot attached to the launch-gate record |
| F15 | Error tracking per D-26 outcome | Test error from API, worker, each dashboard, public menu appears with release SHA and without identifiers |

### 13.4 Public traffic
| # | Task | Verify |
|---|---|---|
| F16 | `menuly.co.in/q/{code}` returns 302 with `no-store`; each open logged | Ten test scans → ten `public.qr_redirected` log lines |
| F17 | CloudFront and origin access logs to the logs bucket in `ap-south-1`, 180-day lifecycle on `cloudfront/`, `origin/` and `cloudwatch/`, 1 year on `cloudtrail/`, restricted access | Bucket policy and per-prefix lifecycle reviewed; a test `GetObject` on each prefix appears in CloudTrail, and a read in another bucket does not (D-89) |
| F18 | Nightly `ops.cdn_rollup` (recomputes last 3 days) | Rebuild of a past week matches stored values (report-accuracy check) |
| F19 | API vs CDN QR-count cross-check | Weekly check runs; difference reported |

### 13.5 Checks and probes
| # | Task | Verify |
|---|---|---|
| F20 | 5-minute Lambda uptime check across all pilot restaurants (D-92) | Check green; failure alarm, a wrong restaurant name and the missing-data case tested |
| F21 | Hourly propagation probe on the `test` restaurant | `ops_probe_runs` shows p95 ≤ 60 s for 7 days before launch |
| F22 | Daily reconciliation with all checks in §4.7 | Seeded mismatch (test restaurant) raises the alarm |
| F23 | `stale-if-error` and origin failover to the S3 fallback copy (D-86) | Drills R1–R11 in `prep/origin-resilience-design.md` §5.7: warm, expired and evicted cache entries; hung origin; database down; paused restaurant; forged host; QR; dashboard error page; concurrent renders |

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
| F30 | RDS connection and DDL logging exported to CloudWatch | Test connection appears in logs |
| F31 | Break-glass procedure documented; read-only DB role default | Dry run with a GitHub `engineer-intervention` issue |
| F32 | PITR, pre-migration snapshots, monthly portable export, S3 versioning | Settings checked; first export produced |
| F33 | Four restore drills (§8.4) | Drill records with timings in the runbook |
| F34 | Weekly Sheets export and monthly GitHub export to the archive | First exports present |
| F35 | Automatic pause at trial end, closing of restaurant dashboard access after the recovery period (D-04b, R25) and paid-lapse grace (D-04) emit their events and alert the team | Test restaurants with back-dated trial and back-dated paid period: menu pauses at day 30; after recovery the menu stays paused and restaurant sessions are revoked and refused; pauses after 7-day grace; a pilot subscription (D-93) prevents the day-30 pause; events present |
| F35a | Offer start/expiry re-render (D-20) | Test offer with a past `valid_to` disappears from the public snapshot within the propagation target; `offer.window_changed` present |
| F35b | Out-of-hours S1 path to the founder by phone (D-47, R25): alarm email to the dedicated alert address raises a high-priority push on the founder's phone | Test alarm outside support hours received audibly on the phone and recorded |
| F36 | Emergency purge audited (D-46) | Test purge on staging produces `cdn.invalidation_*` events and a `cdn_invalidations` row |
| F37 | AWS Budgets alert and cost-allocation tags active (D-78) | Test budget threshold notification received |

### 13.8 Later (not before go-live)
L1–L10 in §2.
