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
  psql(`CREATE TABLE e2e_seed AS SELECT id, password_hash FROM users`);
}

// Back to the seeded state: no sessions, tokens, factors, throttle counters or
// extra users; seeded passwords and languages restored.
export function resetState(): void {
  psql(`
    DELETE FROM sessions;
    DELETE FROM auth_tokens;
    DELETE FROM auth_failures;
    DELETE FROM recovery_codes;
    DELETE FROM totp_factors;
    DELETE FROM restaurant_memberships WHERE user_id NOT IN (SELECT id FROM e2e_seed);
    DELETE FROM users WHERE id NOT IN (SELECT id FROM e2e_seed);
    UPDATE users u SET password_hash = s.password_hash, ui_locale = 'en', status = 'active'
      FROM e2e_seed s WHERE s.id = u.id;
  `);
}
