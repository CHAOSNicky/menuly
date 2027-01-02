import { execFileSync } from "node:child_process";

// The PostgreSQL client; E2E_PSQL names another binary.
export const PSQL = process.env["E2E_PSQL"] ?? "psql";

// Runs SQL on the throwaway e2e database as its superuser (psql, which a
// developer machine and the CI runner both have). Never use this outside e2e.
function psql(sql: string): string {
  const url = process.env["E2E_DATABASE_URL"];
  if (!url) throw new Error("E2E_DATABASE_URL is not set: global setup did not run");
  return execFileSync(PSQL, [url, "-v", "ON_ERROR_STOP=1", "-qAt", "-c", sql], {
    encoding: "utf8",
  });
}

// Runs a script too long for one argument, such as a whole menu.
export function runScript(sql: string): void {
  const url = process.env["E2E_DATABASE_URL"];
  if (!url) throw new Error("E2E_DATABASE_URL is not set: global setup did not run");
  execFileSync(PSQL, [url, "-v", "ON_ERROR_STOP=1", "-qAt", "-f", "-"], { input: sql });
}

// The restaurant of this slug is a real one, which search engines may list (D-34).
export function realRestaurant(slug: string): void {
  psql(`UPDATE restaurants SET kind = 'pilot' WHERE slug = '${slug}';`);
}

// Remembers the seeded users and their password hashes, so each journey can
// start from the seeded state.
export function snapshotSeed(): void {
  psql(`
    CREATE TABLE e2e_seed AS SELECT id, password_hash FROM users;
    CREATE TABLE e2e_seed_restaurants AS
      SELECT id, slug, kind, assigned_to, tax_display, unavailable_default, version, status,
             enabled_locales, onboarding_approved_at, onboarding_approved_by, display_name,
             search_indexable FROM restaurants;
    CREATE TABLE e2e_seed_slug_history AS SELECT restaurant_id, slug FROM restaurant_slug_history;
    CREATE TABLE e2e_seed_memberships AS SELECT id FROM restaurant_memberships;
    CREATE TABLE e2e_seed_profiles AS SELECT * FROM restaurant_profiles;
    CREATE TABLE e2e_seed_internal_roles AS SELECT user_id, role_id FROM internal_role_assignments;
    CREATE TABLE e2e_snap_menus AS SELECT * FROM menus;
    CREATE TABLE e2e_snap_menu_categories AS SELECT * FROM menu_categories;
    CREATE TABLE e2e_snap_menu_items AS SELECT * FROM menu_items;
    CREATE TABLE e2e_snap_menu_item_price_entries AS SELECT * FROM menu_item_price_entries;
    CREATE TABLE e2e_snap_menu_item_revisions AS SELECT * FROM menu_item_revisions;
    CREATE TABLE e2e_snap_vocab_labels AS SELECT * FROM vocab_labels;
  `);
}

// Back to the seeded state: no sessions, tokens, factors, throttle counters, extra
// users or restaurants; internal roles; seeded passwords, languages, slugs, kinds, assignees,
// menu settings and contact details restored; the menus, categories, items, price entries and
// revisions put back as seeded, without photos and with no menu published. The slug rules (triggers) are switched off while the
// slugs are put back: a restored slug was retired by the journey that renamed it.
export function resetState(): void {
  // The queued jobs go first, so that no worker starts one on what is deleted here. A render that
  // was running already may still store its answer in between: then the reset is made once more.
  psql(`DELETE FROM river.river_job;`);
  try {
    reset();
  } catch (error) {
    if (!String((error as { stderr?: unknown }).stderr).includes("foreign key constraint")) {
      throw error;
    }
    reset();
  }
}

// One transaction: it changes everything or nothing.
function reset(): void {
  psql(`
    DELETE FROM owner_notices;
    DELETE FROM subscriptions;
    DELETE FROM public_menus;
    DELETE FROM public_snapshots;
    DELETE FROM publication_items;
    DELETE FROM publication_categories;
    DELETE FROM publication_translations;
    DELETE FROM publications;
    UPDATE menu_items SET approved_photo_version_id = NULL;
    DELETE FROM photo_versions;
    ALTER TABLE approvals DISABLE TRIGGER USER;
    UPDATE approvals SET review_target_id = NULL;
    ALTER TABLE approvals ENABLE TRIGGER USER;
    ALTER TABLE review_targets DISABLE TRIGGER USER;
    UPDATE review_targets SET approval_id = NULL;
    DELETE FROM review_targets;
    ALTER TABLE review_targets ENABLE TRIGGER USER;
    DELETE FROM review_requests;
    DELETE FROM approvals;
    DELETE FROM menu_import_texts;
    UPDATE menu_import_rows SET parent_row_id = NULL;
    DELETE FROM menu_import_rows;
    DELETE FROM menu_import_pages;
    DELETE FROM menu_import_sources;
    DELETE FROM ai_runs;
    DELETE FROM menu_imports;
    DELETE FROM team_changes;
    DELETE FROM change_requests;
    DELETE FROM restaurant_role_switches;
    DELETE FROM translations;
    DELETE FROM restaurant_language_approvers;
    UPDATE vocab_labels l SET label = s.label, reviewed_by = s.reviewed_by, reviewed_at = s.reviewed_at
      FROM e2e_snap_vocab_labels s
     WHERE s.kind = l.kind AND s.code = l.code AND s.locale = l.locale;
    DELETE FROM order_line_requests;
    DELETE FROM order_lines;
    DELETE FROM order_contacts;
    DELETE FROM orders;
    DELETE FROM waiter_calls;
    DELETE FROM table_pin_tries;
    DELETE FROM visit_devices;
    DELETE FROM table_visits;
    DELETE FROM dining_tables;
    DELETE FROM ordering_settings;
    DELETE FROM order_feed;
    UPDATE restaurant_memberships SET counter_access = false, counter_access_by = NULL,
      counter_access_at = NULL WHERE counter_access;
    UPDATE menu_items SET approved_revision_id = NULL;
    DELETE FROM menu_item_revisions;
    DELETE FROM menu_item_price_entries;
    DELETE FROM menu_items;
    DELETE FROM menu_categories;
    DELETE FROM menus;
    INSERT INTO menus SELECT * FROM e2e_snap_menus;
    INSERT INTO menu_categories SELECT * FROM e2e_snap_menu_categories;
    INSERT INTO menu_items SELECT * FROM e2e_snap_menu_items;
    INSERT INTO menu_item_price_entries SELECT * FROM e2e_snap_menu_item_price_entries;
    INSERT INTO menu_item_revisions SELECT * FROM e2e_snap_menu_item_revisions;
    DELETE FROM sessions;
    DELETE FROM auth_tokens;
    DELETE FROM auth_failures;
    DELETE FROM recovery_codes;
    DELETE FROM totp_factors;
    DELETE FROM restaurant_memberships WHERE id NOT IN (SELECT id FROM e2e_seed_memberships);
    DELETE FROM restaurant_memberships WHERE user_id NOT IN (SELECT id FROM e2e_seed);
    DELETE FROM users WHERE id NOT IN (SELECT id FROM e2e_seed);
    ALTER TABLE restaurants DISABLE TRIGGER USER;
    ALTER TABLE restaurant_slug_history DISABLE TRIGGER USER;
    UPDATE restaurants SET approved_branding_revision_id = NULL;
    DELETE FROM branding_revisions;
    DELETE FROM internal_role_assignments a
      WHERE NOT EXISTS (SELECT 1 FROM e2e_seed_internal_roles s
                        WHERE s.user_id = a.user_id AND s.role_id = a.role_id);
    INSERT INTO internal_role_assignments (user_id, role_id, granted_by, granted_at)
      SELECT s.user_id, s.role_id, NULL, now() FROM e2e_seed_internal_roles s
      WHERE NOT EXISTS (SELECT 1 FROM internal_role_assignments a
                        WHERE a.user_id = s.user_id AND a.role_id = s.role_id);
    DELETE FROM restaurant_profiles;
    INSERT INTO restaurant_profiles SELECT * FROM e2e_seed_profiles;
    DELETE FROM internal_restaurant_assignments
      WHERE restaurant_id NOT IN (SELECT id FROM e2e_seed_restaurants);
    DELETE FROM restaurant_slug_history h
      WHERE NOT EXISTS (SELECT 1 FROM e2e_seed_slug_history s
                        WHERE s.restaurant_id = h.restaurant_id AND s.slug = h.slug);
    UPDATE restaurants r SET slug = s.slug, kind = s.kind, assigned_to = s.assigned_to,
        tax_display = s.tax_display, unavailable_default = s.unavailable_default, version = s.version,
        status = s.status, enabled_locales = s.enabled_locales,
        search_indexable = s.search_indexable,
        dashboard_access = 'full', dashboard_access_reason = NULL, menuly_paused_at = NULL,
        churned_at = NULL, churn_reason = NULL,
        onboarding_approved_at = s.onboarding_approved_at,
        onboarding_approved_by = s.onboarding_approved_by, display_name = s.display_name
      FROM e2e_seed_restaurants s WHERE s.id = r.id;
    DELETE FROM restaurants WHERE id NOT IN (SELECT id FROM e2e_seed_restaurants);
    ALTER TABLE restaurants ENABLE TRIGGER USER;
    ALTER TABLE restaurant_slug_history ENABLE TRIGGER USER;
    UPDATE users u SET password_hash = s.password_hash, ui_locale = 'en', status = 'active'
      FROM e2e_seed s WHERE s.id = u.id;
  `);
}

// Approves the seeded drafts of these items, as if their English had been approved: a
// translation is written only for approved English (D-111).
export function approveEnglish(names: string[]): void {
  const list = names.map((name) => `'${name.replace(/'/g, "''")}'`).join(", ");
  psql(`
    UPDATE menu_item_revisions SET state = 'approved' WHERE state = 'draft' AND name_en IN (${list});
    UPDATE menu_items i SET approved_revision_id = r.id
      FROM menu_item_revisions r
     WHERE r.item_id = i.id AND r.state = 'approved' AND r.name_en IN (${list});
  `);
}

// The restaurant of this slug is back in onboarding and its menu shows these languages besides
// English, so the team writes without a recorded request (D-120, D-161).
export function inOnboarding(slug: string, locales: ("kn" | "hi" | "ta")[]): void {
  const list = ["en", ...locales].join(",");
  psql(`
    UPDATE restaurants SET status = 'onboarding', enabled_locales = '{${list}}'
     WHERE slug = '${slug}';
  `);
}

// The menu of this restaurant shows these languages besides English.
export function menuLanguages(slug: string, locales: ("kn" | "hi" | "ta")[]): void {
  const list = ["en", ...locales].join(",");
  psql(`UPDATE restaurants SET enabled_locales = '{${list}}' WHERE slug = '${slug}';`);
}

// `count` more approved items in the category of the seeded "Chef's Special" (price on
// request, so they need no price entry), for a sheet of a realistic size.
export function addApprovedItems(count: number): void {
  psql(`
    CREATE TEMP TABLE added AS
      SELECT gen_random_uuid() AS item_id, g AS n FROM generate_series(1, ${count}) g;
    INSERT INTO menu_items
      SELECT (jsonb_populate_record(i, jsonb_build_object('id', a.item_id, 'sort_order', 100 + a.n,
              'approved_revision_id', NULL))).*
        FROM added a, menu_items i
        JOIN menu_item_revisions r ON r.item_id = i.id
       WHERE r.name_en = 'Chef''s Special';
    INSERT INTO menu_item_revisions
      SELECT (jsonb_populate_record(r, jsonb_build_object('id', gen_random_uuid(), 'item_id', a.item_id,
              'name_en', 'Dish ' || lpad(a.n::text, 3, '0'), 'state', 'approved'))).*
        FROM added a, menu_item_revisions r
       WHERE r.name_en = 'Chef''s Special';
    UPDATE menu_items i SET approved_revision_id = r.id
      FROM menu_item_revisions r, added a
     WHERE r.item_id = i.id AND a.item_id = i.id;
  `);
}

// The email about the team's changes waits for the end of its ten minutes. A journey does not:
// the job is due now.
export function teamChangeEmailDue(): void {
  psql(`
    UPDATE river.river_job SET scheduled_at = now()
     WHERE kind = 'notify.team_changes_email' AND state = 'scheduled';
  `);
}

// The dashboard language of a seeded user; the next reset puts English back.
export function setUILocale(email: string, locale: "en" | "kn" | "hi" | "ta"): void {
  psql(`UPDATE users SET ui_locale = '${locale}' WHERE email = '${email}';`);
}

export interface ApprovalRow {
  capacity: string;
  channel: string;
  approver: string;
  recordedBy: string | null;
  evidenceMethod: string | null;
  evidenceAgreedBy: string | null;
  evidenceNote: string | null;
}

// The approvals of the revisions of the item with this name (the revision's own name),
// oldest first: who approved, in which capacity and channel, and the evidence.
export function approvalsOf(itemName: string): ApprovalRow[] {
  const out = psql(`
    SELECT coalesce(json_agg(row_to_json(r) ORDER BY r.at), '[]') FROM (
      SELECT a.approver_capacity AS capacity, a.channel, u.email AS approver,
             rb.email AS "recordedBy", a.evidence_method AS "evidenceMethod",
             eu.email AS "evidenceAgreedBy", a.evidence_note AS "evidenceNote", a.recorded_at AS at
        FROM approvals a
        JOIN menu_item_revisions v ON v.id = a.target_id AND a.target_type = 'item_revision'
        JOIN users u ON u.id = a.approver_user_id
        LEFT JOIN users rb ON rb.id = a.recorded_by_user_id
        LEFT JOIN users eu ON eu.id = a.evidence_agreed_by_user_id
       WHERE v.name_en = '${itemName.replace(/'/g, "''")}') r;
  `);
  return JSON.parse(out) as ApprovalRow[];
}

// The offers of the item's approved revision: the price entry's label (or "") and the
// offer amount in paise, with the end of the validity window (ISO, UTC) or null.
export function approvedOffersOf(itemName: string): {
  label: string;
  paise: number;
  validTo: string | null;
}[] {
  const out = psql(`
    SELECT coalesce(json_agg(row_to_json(r)), '[]') FROM (
      SELECT coalesce(p.label_code, '') AS label, o.offer_amount_paise AS paise,
             to_char(v.offer_valid_to AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') AS "validTo"
        FROM menu_items i
        JOIN menu_item_revisions v ON v.id = i.approved_revision_id
        JOIN menu_item_revision_offers o ON o.revision_id = v.id
        JOIN menu_item_price_entries p ON p.id = o.price_entry_id
       WHERE v.name_en = '${itemName.replace(/'/g, "''")}') r;
  `);
  return JSON.parse(out) as { label: string; paise: number; validTo: string | null }[];
}

// The price in paise and the decision of each dish of the menu uploads, by English name.
export function importedDishes(): Record<string, { paise: number; state: string }> {
  const out = psql(`
    SELECT coalesce(json_object_agg(t.text,
             json_build_object('paise', (r.prices->0->>'amount_paise')::int, 'state', r.review_state)), '{}')
      FROM menu_import_rows r
      JOIN menu_import_texts t ON t.row_id = r.id AND t.field = 'name' AND t.locale = 'en'
     WHERE r.kind = 'item';
  `);
  return JSON.parse(out) as Record<string, { paise: number; state: string }>;
}

// The restaurant of this slug says its prices include tax, which ordering at tables needs
// (D-131).
export function taxIncluded(slug: string): void {
  psql(`UPDATE restaurants SET tax_display = 'inclusive' WHERE slug = '${slug}'`);
}

// The first phone's time to answer about another phone has passed.
export function mainPhoneDidNotAnswer(): void {
  psql(`UPDATE visit_devices SET asked_at = asked_at - interval '1 minute',
        waiting_since = waiting_since - interval '1 minute' WHERE state = 'asking_main_phone'`);
}
