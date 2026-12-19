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

// Remembers the seeded users and their password hashes, so each journey can
// start from the seeded state.
export function snapshotSeed(): void {
  psql(`
    CREATE TABLE e2e_seed AS SELECT id, password_hash FROM users;
    CREATE TABLE e2e_seed_restaurants AS
      SELECT id, slug, kind, assigned_to, tax_display, unavailable_default, version FROM restaurants;
    CREATE TABLE e2e_seed_slug_history AS SELECT restaurant_id, slug FROM restaurant_slug_history;
    CREATE TABLE e2e_seed_memberships AS SELECT id FROM restaurant_memberships;
    CREATE TABLE e2e_seed_profiles AS SELECT * FROM restaurant_profiles;
    CREATE TABLE e2e_seed_internal_roles AS SELECT user_id, role_id FROM internal_role_assignments;
    CREATE TABLE e2e_snap_menus AS SELECT * FROM menus;
    CREATE TABLE e2e_snap_menu_categories AS SELECT * FROM menu_categories;
    CREATE TABLE e2e_snap_menu_items AS SELECT * FROM menu_items;
    CREATE TABLE e2e_snap_menu_item_price_entries AS SELECT * FROM menu_item_price_entries;
    CREATE TABLE e2e_snap_menu_item_revisions AS SELECT * FROM menu_item_revisions;
  `);
}

// Back to the seeded state: no sessions, tokens, factors, throttle counters, extra
// users or restaurants; internal roles; seeded passwords, languages, slugs, kinds, assignees,
// menu settings and contact details restored; the menus, categories, items, price entries and
// revisions put back as seeded. The slug rules (triggers) are switched off while the
// slugs are put back: a restored slug was retired by the journey that renamed it.
export function resetState(): void {
  psql(`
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
        tax_display = s.tax_display, unavailable_default = s.unavailable_default, version = s.version
      FROM e2e_seed_restaurants s WHERE s.id = r.id;
    DELETE FROM restaurants WHERE id NOT IN (SELECT id FROM e2e_seed_restaurants);
    ALTER TABLE restaurants ENABLE TRIGGER USER;
    ALTER TABLE restaurant_slug_history ENABLE TRIGGER USER;
    UPDATE users u SET password_hash = s.password_hash, ui_locale = 'en', status = 'active'
      FROM e2e_seed s WHERE s.id = u.id;
  `);
}
