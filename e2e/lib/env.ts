// Addresses of the local stack. The dashboards and the API share one HTTPS
// front (dev/Caddyfile); *.menuly.localhost resolves to 127.0.0.1.
export const DOMAIN = "menuly.localhost";
export const HTTPS_PORT = process.env["E2E_HTTPS_PORT"] ?? "8443";
export const API_PORT = process.env["E2E_API_PORT"] ?? "8080";
export const MAILPIT_API = process.env["E2E_MAILPIT_URL"] ?? "http://127.0.0.1:8025";
export const SMTP_PORT = process.env["E2E_SMTP_PORT"] ?? "1025";

// The stand-in for the AI provider (e2e/fake-sarvam.mjs).
export const FAKE_SARVAM_PORT = process.env["E2E_SARVAM_PORT"] ?? "8090";
export const FAKE_SARVAM = `http://127.0.0.1:${FAKE_SARVAM_PORT}`;

// The object storage, as the browser and the API reach it (e2e/storage.Caddyfile).
export const STORAGE_PORT = process.env["E2E_STORAGE_PORT"] ?? "8444";
export const STORAGE_ORIGIN = `https://localhost:${STORAGE_PORT}`;

export const APP_ORIGIN = `https://app.${DOMAIN}:${HTTPS_PORT}`;
export const ADMIN_ORIGIN = `https://admin.${DOMAIN}:${HTTPS_PORT}`;
export const TOSSER_ORIGIN = `https://test-a.${DOMAIN}:${HTTPS_PORT}`;

// Placeholder password of every seeded user (services/api/cmd/menuly/seed.go).
export const SEED_PASSWORD = "CHANGE_ME_E2E_PASSWORD";
export const NEW_PASSWORD = "CHANGE_ME_E2E_NEW_PASSWORD";

export const USERS = {
  owner: "owner@example.test",
  otherOwner: "other-owner@example.test",
  staff: "staff@example.test",
  platformOwner: "platform-owner@example.test",
} as const;
