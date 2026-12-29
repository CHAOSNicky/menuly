import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "../..");

// Runs the clock of the trial and the subscription once, as it would be at `now`
// (services/api/cmd/e2etick, built by make e2e). The reminders are written from 10:00 India
// time and the worker looks every five minutes; a journey waits for neither. The emails are
// still sent by the worker.
export function tickAt(now: Date): void {
  const binary = path.join(root, "services/api/bin/e2etick");
  if (!existsSync(binary)) throw new Error(`${binary} is missing: run make e2e (it builds it)`);
  execFileSync(binary, [now.toISOString()], {
    env: { ...process.env, MENULY_ENV: "test", DATABASE_URL: process.env["E2E_DATABASE_URL"] },
    stdio: ["ignore", "ignore", "pipe"],
  });
}
