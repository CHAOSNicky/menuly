import { en } from "../../packages/i18n/src/en";
import { kn } from "../../packages/i18n/src/kn";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, SEED_PASSWORD, USERS } from "../lib/env";
import { expect, test } from "../lib/test";

// The language chosen on the login screen is kept in localStorage, sent with the
// login and stored on the account, so it follows the user into a fresh browser.
test("ui-language", async ({ page, browser }) => {
  await page.goto(`${APP_ORIGIN}/login`);
  await page
    .getByRole("button", {
      name: en["language.switch_to"].replace("{language}", en["language.name.kn"]),
    })
    .click();
  await expect(page.getByRole("heading", { name: kn["auth.login.title"] })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "kn");
  expect(await page.evaluate(() => localStorage.getItem("menuly.ui_locale"))).toBe("kn");
  await expectAccessible(page);

  await page.getByLabel(kn["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(kn["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: kn["auth.login.submit"] }).click();
  await expect(page.getByRole("heading", { name: kn["home.restaurant.title"] })).toBeVisible();
  await expect(
    page.getByText(kn["home.signed_in_as"].replace("{name}", "Test Owner")),
  ).toBeVisible();
  await expectAccessible(page);

  // A fresh browser context has no localStorage: the login screen is English,
  // and the account's stored language wins after login.
  const fresh = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const next = await fresh.newPage();
    await next.goto(`${APP_ORIGIN}/login`);
    await expect(next.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
    await next.getByLabel(en["auth.email.label"]).fill(USERS.owner);
    await next.getByLabel(en["auth.password.label"]).fill(SEED_PASSWORD);
    await next.getByRole("button", { name: en["auth.login.submit"] }).click();
    await expect(next.getByRole("heading", { name: kn["home.restaurant.title"] })).toBeVisible();
    await expect(next.locator("html")).toHaveAttribute("lang", "kn");
  } finally {
    await fresh.close();
  }
});
