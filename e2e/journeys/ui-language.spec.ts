import { en } from "../../packages/i18n/src/en";
import { hi } from "../../packages/i18n/src/hi";
import { kn } from "../../packages/i18n/src/kn";
import { ta } from "../../packages/i18n/src/ta";
import { expectAccessible } from "../lib/a11y";
import { APP_ORIGIN, SEED_PASSWORD, USERS } from "../lib/env";
import { expect, test } from "../lib/test";
import { expectHome, fillLogin } from "../lib/ui";

// The language chosen on the login screen is kept in localStorage, sent with the
// login and stored on the account, so it follows the user into a fresh browser.
test("ui-language", async ({ page, browser }) => {
  await page.goto(`${APP_ORIGIN}/login`);
  await page.getByRole("combobox", { name: en["language.label"] }).selectOption("kn");
  await expect(page.getByRole("heading", { name: kn["auth.login.title"] })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "kn");
  expect(await page.evaluate(() => localStorage.getItem("menuly.ui_locale"))).toBe("kn");
  await expectAccessible(page);

  await page.getByLabel(kn["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(kn["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: kn["auth.login.submit"] }).click();
  await expectHome(page, "restaurant", { locale: "kn" });
  await expect(page.locator("html")).toHaveAttribute("lang", "kn");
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
    await expectHome(next, "restaurant", { locale: "kn" });
    await expect(next.locator("html")).toHaveAttribute("lang", "kn");
  } finally {
    await fresh.close();
  }
});

// The last language picked before logging in is the one the account keeps.
test("ui-language: Hindi, then Tamil", async ({ page, browser }) => {
  await page.goto(`${APP_ORIGIN}/login`);
  const language = page.getByRole("combobox", { name: en["language.label"] });
  await language.selectOption("hi");
  await expect(page.getByRole("heading", { name: hi["auth.login.title"] })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "hi");
  await expectAccessible(page);
  await page.getByRole("combobox", { name: hi["language.label"] }).selectOption("ta");
  await expect(page.getByRole("heading", { name: ta["auth.login.title"] })).toBeVisible();
  await expect(page.locator("html")).toHaveAttribute("lang", "ta");

  await page.getByLabel(ta["auth.email.label"]).fill(USERS.owner);
  await page.getByLabel(ta["auth.password.label"]).fill(SEED_PASSWORD);
  await page.getByRole("button", { name: ta["auth.login.submit"] }).click();
  await expectHome(page, "restaurant", { locale: "ta" });
  await expectAccessible(page);

  const fresh = await browser.newContext({ ignoreHTTPSErrors: true });
  try {
    const next = await fresh.newPage();
    await fillLogin(next, APP_ORIGIN, USERS.owner);
    await expectHome(next, "restaurant", { locale: "ta" });
    await expect(next.locator("html")).toHaveAttribute("lang", "ta");
  } finally {
    await fresh.close();
  }
});
