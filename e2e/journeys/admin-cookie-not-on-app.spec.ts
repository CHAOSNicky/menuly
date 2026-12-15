import { request } from "@playwright/test";
import { ADMIN_ORIGIN, APP_ORIGIN, TOSSER_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { fillLogin } from "../lib/ui";

const ADMIN_COOKIE = "__Host-menuly_admin";

// The admin cookie belongs to admin. alone: a browser never sends it to app. or
// a restaurant host, and the API does not read it there (separate boundaries, D-01).
test("admin-cookie-not-on-app", async ({ browser }) => {
  const ctx = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const page = await ctx.newPage();
    // A password alone starts an admin session that waits for its second
    // factor; it already holds the cookie.
    await fillLogin(page, ADMIN_ORIGIN, USERS.platformOwner);
    await expect(page).toHaveURL(`${ADMIN_ORIGIN}/totp/enrol`);
    const cookie = (await ctx.cookies(ADMIN_ORIGIN)).find((c) => c.name === ADMIN_COOKIE);
    expect(cookie?.value).toBeTruthy();
    expect(cookie?.secure).toBe(true);
    expect(cookie?.httpOnly).toBe(true);
    expect(cookie?.sameSite).toBe("Strict");
    expect(cookie?.domain).toBe("admin.menuly.localhost");

    // The cookie jar offers it to no other host.
    for (const origin of [APP_ORIGIN, TOSSER_ORIGIN]) {
      expect((await ctx.cookies(origin)).map((c) => c.name)).not.toContain(ADMIN_COOKIE);
    }

    // Every request of the context is recorded with the Cookie header the browser
    // sent; the promises are awaited before anything is asserted.
    const seen: Promise<{ url: string; admin: boolean }>[] = [];
    ctx.on("request", (req) => {
      seen.push(
        req.allHeaders().then((headers) => ({
          url: req.url(),
          admin: (headers["cookie"] ?? "").includes(ADMIN_COOKIE),
        })),
      );
    });
    const sentTo = async (origin: string) =>
      (await Promise.all(seen)).filter((r) => r.url.startsWith(origin) && r.admin);

    // Positive control: the same listener sees the cookie on a request to admin.
    await page.evaluate(() => fetch("/api/auth/session"));
    expect(await sentTo(ADMIN_ORIGIN)).not.toHaveLength(0);

    // Requests to app. and to a restaurant host carry no admin cookie.
    const other = await ctx.newPage();
    await other.goto(`${APP_ORIGIN}/login`);
    await other.evaluate(() => fetch("/api/auth/session"));
    await other.goto(`${TOSSER_ORIGIN}/`);
    await other.goto(`${APP_ORIGIN}/login`);
    expect((await Promise.all(seen)).some((r) => r.url.startsWith(APP_ORIGIN))).toBe(true);
    expect(await sentTo(APP_ORIGIN)).toEqual([]);
    expect(await sentTo(TOSSER_ORIGIN)).toEqual([]);

    // Even handed to app. by hand, the API there does not accept it.
    const raw = await request.newContext({ ignoreHTTPSErrors: true });
    try {
      const header = { Cookie: `${ADMIN_COOKIE}=${cookie?.value ?? ""}` };
      expect((await raw.get(`${APP_ORIGIN}/api/auth/session`, { headers: header })).status()).toBe(
        401,
      );
      expect(
        (await raw.get(`${ADMIN_ORIGIN}/api/auth/session`, { headers: header })).status(),
      ).toBe(200);
    } finally {
      await raw.dispose();
    }
  } finally {
    await ctx.close();
  }
});
