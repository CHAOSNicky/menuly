import { expect } from "@playwright/test";
import type { Locator, Page } from "@playwright/test";
import { en } from "../../packages/i18n/src/en";
import { hi } from "../../packages/i18n/src/hi";
import { kn } from "../../packages/i18n/src/kn";
import { ta } from "../../packages/i18n/src/ta";
import { ADMIN_ORIGIN, SEED_PASSWORD } from "./env";
import { expectAccessible } from "./a11y";
import { totpCode } from "./totp";

// Fills and submits the login form of a dashboard (English).
export async function fillLogin(
  page: Page,
  origin: string,
  email: string,
  password = SEED_PASSWORD,
): Promise<void> {
  await page.goto(`${origin}/login`);
  await page.getByLabel(en["auth.email.label"]).fill(email);
  await page.getByLabel(en["auth.password.label"]).fill(password);
  await page.getByRole("button", { name: en["auth.login.submit"] }).click();
}

// The sidebar. Below 900 px it is behind the Menu button, which this opens first: a link
// that is not offered must be looked for in the open sidebar, never in the closed one.
export async function sidebar(
  page: Page,
  locale: "en" | "kn" | "hi" | "ta" = "en",
): Promise<Locator> {
  const strings = { en, kn, hi, ta }[locale];
  const nav = page.getByRole("navigation", { name: strings["shell.nav.label"] });
  const button = page.getByRole("button", { name: strings["shell.menu"], exact: true });
  await expect(nav.or(button).first()).toBeVisible();
  if ((await button.isVisible()) && (await button.getAttribute("aria-expanded")) === "false")
    await button.click();
  await expect(nav).toBeVisible();
  return nav;
}

// The start page after login. The restaurant dashboard opens the user's only restaurant
// (its name is the heading) or the picker; the admin dashboard opens the restaurant list.
// Either way the shell is there: the main navigation and the account link.
export async function expectHome(
  page: Page,
  app: "restaurant" | "admin",
  options: { restaurant?: string; picker?: true; locale?: "en" | "kn" | "hi" | "ta" } = {},
): Promise<void> {
  const strings = { en, kn, hi, ta }[options.locale ?? "en"];
  await sidebar(page, options.locale);
  await expect(page.getByRole("link", { name: strings["shell.account.link"] })).toBeVisible();
  const menu = page.getByRole("button", { name: strings["shell.menu"], exact: true });
  if (await menu.isVisible()) await menu.click();
  const heading =
    app === "admin"
      ? strings["admin.restaurants.title"]
      : options.picker
        ? strings["restaurant.picker.title"]
        : (options.restaurant ?? "E2E Cafe");
  await expect(page.getByRole("heading", { level: 1, name: heading })).toBeVisible();
}

export async function logout(page: Page): Promise<void> {
  await sidebar(page);
  await page.getByRole("button", { name: en["auth.logout"] }).click();
  await expect(page.getByRole("heading", { name: en["auth.login.title"] })).toBeVisible();
}

// Logs a seeded internal user in at the admin dashboard. The seed gives no second factor,
// so the first login enrols one (D-09): the secret is read from the screen, the code
// entered, the recovery codes acknowledged. Returns the secret for a later login.
export async function loginInternal(page: Page, email: string): Promise<string> {
  await fillLogin(page, ADMIN_ORIGIN, email);
  await expect(page.getByRole("heading", { name: en["auth.enrol.title"] })).toBeVisible();
  const secret = (await page.locator(".auth-secret").textContent()) ?? "";
  await page.getByLabel(en["auth.enrol.confirm_label"]).fill(totpCode(secret));
  await page.getByRole("button", { name: en["auth.enrol.confirm_submit"] }).click();
  await expect(page.getByRole("heading", { name: en["auth.recovery.title"] })).toBeVisible();
  await page.getByLabel(en["auth.recovery.stored"]).check();
  await page.getByRole("button", { name: en["common.continue"] }).click();
  await expectHome(page, "admin");
  return secret;
}

// Shows the restaurants of everyone: the list opens on "Assigned to me".
export async function listEveryone(page: Page): Promise<void> {
  await page.goto(`${ADMIN_ORIGIN}/restaurants`);
  await page.getByLabel(en["admin.field.assignee"]).selectOption("all");
}

// Accepts an invitation from its email link and logs in at the restaurant dashboard.
export async function acceptInvitation(page: Page, link: string, password: string): Promise<void> {
  await page.goto(link);
  await page.getByLabel(en["auth.password.label"]).fill(password);
  await expectAccessible(page);
  await page.getByRole("button", { name: en["auth.invite.submit"] }).click();
  await expect(page.getByRole("status")).toHaveText(en["auth.invite.done_new"]);
}

// The team sends the whole menu of a restaurant for its first approval (D-162), from the
// admin dashboard's restaurant list.
export async function sendMenu(page: Page, restaurant = "E2E Cafe"): Promise<void> {
  await listEveryone(page);
  await page.getByRole("link", { name: restaurant }).click();
  await page.getByRole("button", { name: en["send_menu.send"] }).click();
  await expect(page.getByText(en["send_menu.sent"])).toBeVisible();
}
