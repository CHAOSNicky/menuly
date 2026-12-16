import { request } from "@playwright/test";
import { APP_ORIGIN, TOSSER_ORIGIN, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

const SESSION_COOKIE = "__Host-menuly_app";

// A page on a sibling host plants cookies for the dashboard (doc 12). The
// browser refuses the __Host- ones; a domain cookie of another name is ignored
// by the API; two __Host- cookies in one request (a crafted request, since a
// browser cannot hold two) are unauthenticated, never the first or the last.
test("cookie-tossing", async ({ browser }) => {
  const victimCtx = await browser.newContext({ ignoreHTTPSErrors: true });
  const attackerCtx = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const victim = await victimCtx.newPage();
    await fillLogin(victim, APP_ORIGIN, USERS.owner);
    await expectHome(victim, "restaurant");
    const victimToken = (await victimCtx.cookies(APP_ORIGIN)).find(
      (c) => c.name === SESSION_COOKIE,
    );
    expect(victimToken?.value).toBeTruthy();

    const attacker = await attackerCtx.newPage();
    await fillLogin(attacker, APP_ORIGIN, USERS.otherOwner);
    await expectHome(attacker, "restaurant", { restaurant: "E2E Bistro" });
    const attackerToken = (await attackerCtx.cookies(APP_ORIGIN)).find(
      (c) => c.name === SESSION_COOKIE,
    );
    expect(attackerToken?.value).toBeTruthy();
    expect(attackerToken?.value).not.toBe(victimToken?.value);

    // The victim visits the attacker's page, which tosses the attacker's session token.
    const tosser = await victimCtx.newPage();
    await tosser.goto(`${TOSSER_ORIGIN}/#token=${attackerToken?.value ?? ""}`);
    await expect(tosser.locator("#result")).not.toBeEmpty();
    // The tosser's own jar never holds the __Host- cookies it tried to plant.
    const planted = JSON.parse((await tosser.locator("#result").textContent()) ?? "{}") as {
      visible: string[];
    };
    expect(planted.visible).not.toContain("__Host-menuly_app");

    // The jar of the dashboard host: still exactly one session cookie, the victim's own.
    const jar = await victimCtx.cookies(APP_ORIGIN);
    const sessionCookies = jar.filter((c) => c.name === SESSION_COOKIE);
    expect(sessionCookies).toHaveLength(1);
    expect(sessionCookies[0]?.value).toBe(victimToken?.value);
    expect(sessionCookies[0]?.domain).toBe("app.menuly.localhost");
    // No cookie of a __Host- name carries a Domain or a narrower Path.
    for (const cookie of await victimCtx.cookies()) {
      if (cookie.name.startsWith("__Host-")) {
        expect(cookie.domain.startsWith(".")).toBe(false);
        expect(cookie.path).toBe("/");
      }
    }

    // The victim is still signed in as themselves, never as the attacker.
    await victim.reload();
    await expectHome(victim, "restaurant");
    await victim.goto(`${APP_ORIGIN}/account`);
    await expect(victim.getByText("Test Owner")).toBeVisible();
    await victim.goto(APP_ORIGIN);
    const who = await victim.evaluate(async () => {
      const response = await fetch("/api/auth/session");
      return (await response.json()) as { user?: { email: string } };
    });
    expect(who.user?.email).toBe(USERS.owner);

    // Crafted request: two __Host-menuly_app values, in both orders, are unauthenticated.
    const raw = await request.newContext({ baseURL: APP_ORIGIN, ignoreHTTPSErrors: true });
    try {
      const get = (cookie: string) => raw.get("/api/auth/session", { headers: { Cookie: cookie } });
      const v = victimToken?.value ?? "";
      const a = attackerToken?.value ?? "";
      expect((await get(`${SESSION_COOKIE}=${v}`)).status()).toBe(200);
      expect((await get(`${SESSION_COOKIE}=${v}; ${SESSION_COOKIE}=${a}`)).status()).toBe(401);
      expect((await get(`${SESSION_COOKIE}=${a}; ${SESSION_COOKIE}=${v}`)).status()).toBe(401);
      // A non-prefixed cookie of the same suffix is never read.
      expect((await get(`menuly_app=${a}`)).status()).toBe(401);
    } finally {
      await raw.dispose();
    }

    // The failed attempts did not end the victim's session.
    await victim.reload();
    await expectHome(victim, "restaurant");
  } finally {
    await victimCtx.close();
    await attackerCtx.close();
  }
});
