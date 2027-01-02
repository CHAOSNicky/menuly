import { execFileSync, spawn } from "node:child_process";
import type { ChildProcess } from "node:child_process";
import { existsSync, mkdirSync, openSync, readFileSync, rmSync } from "node:fs";
import { lookup } from "node:dns/promises";
import { request as httpsRequest } from "node:https";
import path from "node:path";
import { fileURLToPath } from "node:url";
import {
  API_PORT,
  DOMAIN,
  FAKE_SARVAM,
  FAKE_SARVAM_PORT,
  HTTPS_PORT,
  MAILPIT_API,
  SMTP_PORT,
  STORAGE_ORIGIN,
  STORAGE_PORT,
} from "./lib/env";
import { PSQL, snapshotSeed } from "./lib/db";

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const runDir = path.join(root, "e2e", ".run");
const children: { name: string; process: ChildProcess }[] = [];

function fail(message: string): never {
  throw new Error(`e2e setup: ${message}`);
}

async function waitFor(what: string, probe: () => Promise<boolean>, ms = 30_000): Promise<void> {
  const deadline = Date.now() + ms;
  while (Date.now() < deadline) {
    if (await probe().catch(() => false)) return;
    await new Promise((resolve) => setTimeout(resolve, 200));
  }
  fail(`${what} did not become ready within ${ms / 1000} s (logs in e2e/.run)`);
}

const http = (url: string) => async () => (await fetch(url)).ok;
// Caddy's local root certificate (XDG_DATA_HOME of the Caddy started below).
const localRoot = (data: string) => path.join(runDir, data, "caddy/pki/authorities/local/root.crt");
const caddyRoot = localRoot("caddy-data");
// The front of the object storage is a Caddy of its own, with its own root.
const storageRoot = localRoot("storage-front");

// An HTTPS GET to Caddy that trusts only Caddy's own local root: any answer from
// the dashboard host means the certificate is issued and verifies, and the site
// is served. Until Caddy has written its root, the probe is not ready.
const https = (url: string, root: string) => () =>
  new Promise<boolean>((resolve) => {
    if (!existsSync(root)) return resolve(false);
    const ca = readFileSync(root);
    const request = httpsRequest(url, { ca, timeout: 2000 }, (response) => {
      response.resume();
      resolve((response.statusCode ?? 500) < 500);
    });
    request.once("timeout", () => (request.destroy(), resolve(false)));
    request.once("error", () => resolve(false));
    request.end();
  });

function start(name: string, command: string, args: string[], env: NodeJS.ProcessEnv): void {
  const log = openSync(path.join(runDir, `${name}.log`), "w");
  const child = spawn(command, args, { env, stdio: ["ignore", log, log], cwd: root });
  child.once("error", (error) => console.error(`e2e: cannot start ${name}: ${error.message}`));
  children.push({ name, process: child });
}

async function stopAll(): Promise<void> {
  for (const { process: child } of children.reverse()) child.kill("SIGTERM");
  await new Promise((resolve) => setTimeout(resolve, 500));
  for (const { process: child } of children) if (child.exitCode === null) child.kill("SIGKILL");
}

function databaseUrls(): { admin: string; e2e: string; name: string } {
  const admin = process.env["E2E_ADMIN_DATABASE_URL"] ?? process.env["DATABASE_URL"];
  if (!admin) fail("set DATABASE_URL (a superuser of a local PostgreSQL, see .env.example)");
  const name = `menuly_e2e_${process.pid}`;
  const url = new URL(admin);
  url.pathname = `/${name}`;
  return { admin, e2e: url.toString(), name };
}

export default async function globalSetup(): Promise<() => Promise<void>> {
  for (const host of ["app", "admin", "test-a", "e2e-cafe", "e2e-bistro"]) {
    await lookup(`${host}.${DOMAIN}`).catch(() =>
      fail(
        `${host}.${DOMAIN} does not resolve: add "127.0.0.1 ${DOMAIN} app.${DOMAIN} admin.${DOMAIN} test-a.${DOMAIN} e2e-cafe.${DOMAIN} e2e-bistro.${DOMAIN}" to /etc/hosts`,
      ),
    );
  }
  const binary = process.env["E2E_MENULY_BIN"] ?? path.join(root, "services/api/bin/menuly");
  if (!existsSync(binary)) fail(`${binary} is missing: run make e2e (it builds the API)`);
  for (const app of ["public-menu", "restaurant-dashboard", "admin-dashboard"]) {
    if (!existsSync(path.join(root, "apps", app, "dist/index.html"))) {
      fail(`apps/${app}/dist is missing: run make e2e (it builds the apps)`);
    }
  }
  rmSync(runDir, { recursive: true, force: true });
  mkdirSync(runDir, { recursive: true });

  const db = databaseUrls();
  let mailStartedHere = false;
  try {
    // Mail capture: one that is already running, a local binary, or docker compose.
    const mailUp = http(`${MAILPIT_API}/api/v1/info`);
    if (!(await mailUp().catch(() => false))) {
      const bin = process.env["E2E_MAILPIT_BIN"] ?? "mailpit";
      try {
        execFileSync(bin, ["--help"], {
          stdio: "ignore",
          env: { ...process.env, MP_DISABLE_VERSION_CHECK: "1" },
        });
        start(
          "mailpit",
          bin,
          ["--smtp", `127.0.0.1:${SMTP_PORT}`, "--listen", new URL(MAILPIT_API).host],
          {
            ...process.env,
            MP_DISABLE_VERSION_CHECK: "1",
          },
        );
      } catch {
        execFileSync("docker", ["compose", "up", "-d", "--wait", "mail"], {
          cwd: root,
          stdio: "inherit",
        });
        mailStartedHere = true;
      }
      await waitFor("Mailpit", mailUp);
    }

    // Object storage: a server that is already running, else SeaweedFS as a
    // binary, which the script downloads once and checks (no Docker needed).
    const storage = {
      S3_ENDPOINT: "http://127.0.0.1:8333",
      S3_ACCESS_KEY_ID: process.env["S3_ACCESS_KEY_ID"] ?? "CHANGE_ME_LOCAL_ACCESS_KEY",
      S3_SECRET_ACCESS_KEY: process.env["S3_SECRET_ACCESS_KEY"] ?? "CHANGE_ME_LOCAL_SECRET_KEY",
    };
    const seaweed = path.join(root, "scripts/seaweedfs.sh");
    const storageEnv = { ...process.env, ...storage };
    // Any answer, a refusal included, means a server is there.
    const storageUp = async () => (await fetch(storage.S3_ENDPOINT)).status > 0;
    if (!(await storageUp().catch(() => false))) {
      start("storage", seaweed, ["run"], storageEnv);
      // The first run downloads the binary.
      await waitFor("object storage", storageUp, 180_000);
    }
    for (const args of [["ready"], ["bucket", "menuly-e2e"]]) {
      execFileSync(seaweed, args, { env: storageEnv, stdio: ["ignore", "ignore", "inherit"] });
    }

    start(
      "storage-front",
      "caddy",
      ["run", "--config", path.join(root, "e2e/storage.Caddyfile"), "--adapter", "caddyfile"],
      {
        ...process.env,
        E2E_STORAGE_PORT: STORAGE_PORT,
        XDG_DATA_HOME: path.join(runDir, "storage-front"),
        XDG_CONFIG_HOME: path.join(runDir, "storage-front"),
      },
    );
    await waitFor("the front of the object storage", https(STORAGE_ORIGIN, storageRoot));

    adminSql(db.admin, `CREATE DATABASE ${db.name}`);
    process.env["E2E_DATABASE_URL"] = db.e2e;
    // For the journey that weighs the public menu: where the pictures are served from, and
    // the certificates its browser is told to accept.
    process.env["E2E_MEDIA_DIR"] = path.join(runDir, "media");
    process.env["E2E_CADDY_CERTS"] = path.dirname(caddyRoot);

    const apiEnv: NodeJS.ProcessEnv = {
      ...process.env,
      MENULY_ENV: "test",
      DATABASE_URL: db.e2e,
      MENULY_HTTP_ADDR: `127.0.0.1:${API_PORT}`,
      MENULY_ORIGIN_PORT: HTTPS_PORT,
      SMTP_HOST: "127.0.0.1",
      SMTP_PORT,
      ...storage,
      S3_ENDPOINT: STORAGE_ORIGIN,
      AWS_CA_BUNDLE: storageRoot,
      MENULY_S3_BUCKET: "menuly-e2e",
      AWS_REGION: "ap-south-1",
      // Never the real provider, and never a real key.
      MENULY_SARVAM_URL: FAKE_SARVAM,
      MENULY_SARVAM_KEY: "CHANGE_ME_E2E_PROVIDER_KEY",
      MENULY_MEDIA_DIR: path.join(runDir, "media"),
      // The built public menu page, which the API fills.
      MENULY_PUBLIC_MENU_DIR: path.join(root, "apps/public-menu/dist"),
    };
    for (const args of [
      ["db", "roles"],
      ["migrate", "up"],
      ["seed", "e2e"],
    ]) {
      execFileSync(binary, args, { env: apiEnv, stdio: ["ignore", "ignore", "inherit"] });
    }
    snapshotSeed();

    start("sarvam", process.execPath, [path.join(root, "e2e/fake-sarvam.mjs")], {
      ...process.env,
      FAKE_SARVAM_PORT,
    });
    await waitFor("the provider stand-in", http(`${FAKE_SARVAM}/control`));
    start("api", binary, ["serve"], apiEnv);
    // The worker serves its own health endpoint: a port of its own.
    const workerPort = Number(API_PORT) + 1;
    start("worker", binary, ["worker"], {
      ...apiEnv,
      MENULY_HTTP_ADDR: `127.0.0.1:${workerPort}`,
    });
    await waitFor("the API", http(`http://127.0.0.1:${API_PORT}/health/ready`));
    await waitFor("the worker", http(`http://127.0.0.1:${workerPort}/health/ready`));

    start(
      "caddy",
      "caddy",
      ["run", "--config", path.join(root, "dev/Caddyfile"), "--adapter", "caddyfile"],
      {
        ...process.env,
        MENULY_DEV_ROOT: root,
        MENULY_MEDIA_DIR: path.join(runDir, "media"),
        // Only under make e2e: one client address per request (dev/Caddyfile).
        MENULY_E2E_PROXY: "e2e-client-ip",
        XDG_DATA_HOME: path.join(runDir, "caddy-data"),
        XDG_CONFIG_HOME: path.join(runDir, "caddy-config"),
      },
    );
    await waitFor("Caddy", https(`https://app.${DOMAIN}:${HTTPS_PORT}/`, caddyRoot));
  } catch (error) {
    await stopAll();
    adminSql(db.admin, `DROP DATABASE IF EXISTS ${db.name} WITH (FORCE)`);
    throw error;
  }

  return async () => {
    await stopAll();
    adminSql(db.admin, `DROP DATABASE IF EXISTS ${db.name} WITH (FORCE)`);
    if (mailStartedHere)
      execFileSync("docker", ["compose", "stop", "mail"], { cwd: root, stdio: "ignore" });
  };
}

function adminSql(url: string, sql: string): void {
  execFileSync(PSQL, [url, "-v", "ON_ERROR_STOP=1", "-qAt", "-c", sql], {
    stdio: ["ignore", "ignore", "inherit"],
  });
}
